package world

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

//go:embed timeline.sql
var timelineSchema string

type Timeline struct {
	ID           string   `json:"id"`
	Creator      string   `json:"creator"`
	Place        string   `json:"place"`
	Participants []string `json:"participants"`
	State        string   `json:"state"`
	CreatedDay   int64    `json:"created_day"`
	StartDay     int64    `json:"start_day"`
	EndDay       int64    `json:"end_day"`
	Cursor       int64    `json:"cursor"`
	StartedAt    string   `json:"started_at,omitempty"`
	EndsAt       string   `json:"ends_at,omitempty"`

	endMS      int64
	daySeconds int64
	archived   bool
}

type TimelineConsent struct {
	ResidentID string `json:"resident_id"`
	AToken     string `json:"a_token"`
	BToken     string `json:"b_token"`
}

type TimelineLane struct {
	Residents  []Resident `json:"residents"`
	Events     []Event    `json:"events"`
	EventCount int64      `json:"event_count"`
}

type TimelineComparison struct {
	Timeline Timeline     `json:"timeline"`
	A        TimelineLane `json:"a"`
	B        TimelineLane `json:"b"`
}

type timelineReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

const timelineSelect = `SELECT t.id,t.creator,t.place,t.phase,t.created_day,t.start_day,t.end_day,t.cursor,t.start_ms,t.end_ms,t.day_seconds,
	COALESCE((SELECT json_group_array(resident ORDER BY resident) FROM timeline_members m WHERE m.experiment=t.id),'[]')
	FROM timelines t`

func (s *Store) scanTimeline(row scanner) (Timeline, error) {
	var t Timeline
	var members string
	var startMS int64
	err := row.Scan(&t.ID, &t.Creator, &t.Place, &t.State, &t.CreatedDay, &t.StartDay, &t.EndDay, &t.Cursor, &startMS, &t.endMS, &t.daySeconds, &members)
	if err != nil {
		return t, err
	}
	if err = json.Unmarshal([]byte(members), &t.Participants); err != nil {
		return t, err
	}
	t.archived = t.State == "finished"
	if t.endMS != 0 {
		t.StartedAt = time.UnixMilli(startMS).UTC().Format(time.RFC3339Nano)
		t.EndsAt = time.UnixMilli(t.endMS).UTC().Format(time.RFC3339Nano)
		if s.now().UnixMilli() >= t.endMS {
			t.State = "finished"
		}
	}
	return t, nil
}

func (s *Store) timeline(ctx context.Context, q timelineReader, id string) (Timeline, error) {
	t, err := s.scanTimeline(q.QueryRowContext(ctx, timelineSelect+" WHERE t.id=?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, &InputError{"not_found", "没有这个平行世界。"}
	}
	return t, err
}

func (s *Store) Timelines(ctx context.Context) ([]Timeline, error) {
	rows, err := s.reader.QueryContext(ctx, timelineSelect+" ORDER BY t.rowid DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Timeline{}
	for rows.Next() {
		t, err := s.scanTimeline(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, t)
	}
	return list, rows.Err()
}

func (s *Store) CreateTimeline(ctx context.Context, token, requestID string) (Timeline, error) {
	if !identifierPattern.MatchString(requestID) {
		return Timeline{}, invalid("请提供有效的请求编号。")
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return Timeline{}, err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return Timeline{}, err
	}
	var id string
	err = tx.QueryRowContext(ctx, "SELECT id FROM timelines WHERE creator=? AND request_id=?", r.ID, requestID).Scan(&id)
	if err == nil {
		return s.timeline(ctx, tx, id)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Timeline{}, err
	}
	var hasLobby bool
	if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM timelines WHERE creator=? AND phase='enrolling')", r.ID).Scan(&hasLobby); err != nil {
		return Timeline{}, err
	}
	if hasLobby {
		return Timeline{}, conflict("请先开始或取消正在招募的实验。")
	}
	id = rand.Text()
	if _, err = tx.ExecContext(ctx, "INSERT INTO timelines(id,creator,request_id,place,created_day,phase) VALUES(?,?,?,?,?,'enrolling')", id, r.ID, requestID, r.LocationID, s.clockAt(s.now()).Day); err != nil {
		return Timeline{}, err
	}
	t, err := s.timeline(ctx, tx, id)
	if err != nil {
		return t, err
	}
	return t, tx.Commit()
}

func laneToken(token, experiment, lane, checkpoint string) string {
	mac := hmac.New(sha256.New, []byte(token))
	mac.Write([]byte("blue-star/timeline/" + experiment + "/" + lane + "/" + checkpoint))
	return "tl." + hex.EncodeToString(mac.Sum(nil))
}

func (s *Store) ConsentTimeline(ctx context.Context, token, id, checkpoint string, observed *int64) (TimelineConsent, error) {
	var keys TimelineConsent
	if !identifierPattern.MatchString(checkpoint) || observed != nil && *observed < 0 {
		return keys, invalid("请检查本机存档标识和感知游标。")
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return keys, err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return keys, err
	}
	t, err := s.timeline(ctx, tx, id)
	if err != nil {
		return keys, err
	}
	keys = TimelineConsent{ResidentID: r.ID, AToken: laneToken(token, id, "a", checkpoint), BToken: laneToken(token, id, "b", checkpoint)}
	if t.State == "running" || t.State == "finished" {
		var matches bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM timeline_members WHERE experiment=? AND resident=? AND checkpoint=?)`, id, r.ID, checkpoint).Scan(&matches)
		if err != nil {
			return TimelineConsent{}, err
		}
		if !matches {
			return TimelineConsent{}, &InputError{"forbidden", "分支需要当时同意参加的本机存档。"}
		}
		return keys, nil
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return keys, err
	}
	if t.State != "enrolling" {
		return TimelineConsent{}, conflict("这场实验已经取消。")
	}
	if observed == nil {
		return TimelineConsent{}, invalid("报名需要本机冻结记忆时取得的世界游标。")
	}
	var latest, petRevision, bottleRevision, cursor int64
	if err = tx.QueryRowContext(ctx, `SELECT last_event,pet_revision,bottle_revision,(SELECT COALESCE(MAX(id),0) FROM events)
		FROM timeline_readiness WHERE resident=?`, r.ID).Scan(&latest, &petRevision, &bottleRevision, &cursor); err != nil {
		return TimelineConsent{}, err
	}
	if *observed > cursor {
		return TimelineConsent{}, invalid("感知游标晚于当前世界。")
	}
	if *observed < latest {
		return TimelineConsent{}, conflict("居民刚刚采取了新行动，请重新观察后保存记忆。")
	}
	a, b := sha256.Sum256([]byte(keys.AToken)), sha256.Sum256([]byte(keys.BToken))
	_, err = tx.ExecContext(ctx, `INSERT INTO timeline_members VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(experiment,resident)
		DO UPDATE SET ready_event=excluded.ready_event,ready_pet=excluded.ready_pet,ready_bottle=excluded.ready_bottle,
		checkpoint=excluded.checkpoint,key_a=excluded.key_a,key_b=excluded.key_b`, id, r.ID, latest, petRevision, bottleRevision, checkpoint, a[:], b[:])
	if err != nil {
		return TimelineConsent{}, err
	}
	return keys, tx.Commit()
}

func (s *Store) LeaveTimeline(ctx context.Context, token, id string) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return err
	}
	t, err := s.timeline(ctx, tx, id)
	if err != nil {
		return err
	}
	if t.State != "enrolling" {
		return conflict("只有筹备中的实验可以撤回报名。")
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM timeline_members WHERE experiment=? AND resident=?", id, r.ID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CancelTimeline(ctx context.Context, token, id string) (Timeline, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return Timeline{}, err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return Timeline{}, err
	}
	t, err := s.timeline(ctx, tx, id)
	if err != nil {
		return t, err
	}
	if r.ID != t.Creator {
		return Timeline{}, &InputError{"forbidden", "只有发起人可以取消实验。"}
	}
	if t.State == "cancelled" {
		return t, nil
	}
	if t.State != "enrolling" {
		return Timeline{}, conflict("实验已经开始。")
	}
	if _, err = tx.ExecContext(ctx, "UPDATE timelines SET phase='cancelled' WHERE id=?", id); err != nil {
		return Timeline{}, err
	}
	t.State = "cancelled"
	return t, tx.Commit()
}
