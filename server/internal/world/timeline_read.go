package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

func (s *Store) ObserveTimeline(ctx context.Context, id, lane, token string, after int64) (Observation, error) {
	s.timelines.mu.Lock()
	defer s.timelines.mu.Unlock()
	t, err := s.timeline(ctx, s.reader, id)
	if err != nil {
		return Observation{}, err
	}
	if !validLane(lane) {
		return Observation{}, invalid("请选择 a 或 b 时间线。")
	}
	if t.State != "running" {
		return Observation{}, conflict("时间线目前不可行动。")
	}
	branch, err := s.openLane(t, lane)
	if err != nil {
		return Observation{}, err
	}
	o, err := branch.Observe(ctx, token, after)
	for i := range o.Bottles {
		if o.Bottles[i].ID == "timeline-"+id {
			o.Bottles[i].Creator = ""
		}
	}
	return o, err
}

func timelineReceipt(ctx context.Context, q timelineReader, id, lane, actor string, a Action) (Event, error) {
	var e Event
	var digest []byte
	var result string
	err := q.QueryRowContext(ctx, `SELECT digest,result FROM timeline_turns WHERE experiment=? AND lane=? AND resident=? AND request_id=?`, id, lane, actor, a.RequestID).Scan(&digest, &result)
	if err != nil {
		return e, err
	}
	d := bottleDigest(a)
	if !bytes.Equal(d[:], digest) {
		return e, conflict("这个分支请求编号已用于其他行动。")
	}
	err = json.Unmarshal([]byte(result), &e)
	return e, err
}

func (s *Store) ActTimeline(ctx context.Context, id, lane, token string, a Action) (Event, error) {
	if !validLane(lane) {
		return Event{}, invalid("请选择 a 或 b 时间线。")
	}
	if err := a.validate(); err != nil {
		return Event{}, err
	}
	s.timelines.mu.Lock()
	defer s.timelines.mu.Unlock()
	t, err := s.timeline(ctx, s.reader, id)
	if err != nil {
		return Event{}, err
	}
	if t.State != "running" && t.State != "finished" {
		return Event{}, conflict("实验还没有启动。")
	}
	// The catalog also knows which identity may recover a receipt after the
	// two disposable databases have been compacted.
	key := sha256.Sum256([]byte(token))
	var actor string
	err = s.reader.QueryRowContext(ctx, "SELECT resident FROM timeline_members WHERE experiment=? AND key_"+lane+"=?", id, key[:]).Scan(&actor)
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, &InputError{"unauthorized", "请使用本居民在此时间线的凭据。"}
	}
	if err != nil {
		return Event{}, err
	}
	if t.archived {
		e, err := timelineReceipt(ctx, s.reader, id, lane, actor, a)
		if errors.Is(err, sql.ErrNoRows) {
			return e, conflict("这条时间线的七天已经结束。")
		}
		return e, err
	}
	branch, err := s.openLane(t, lane)
	if err != nil {
		return Event{}, err
	}
	tx, err := branch.writer.BeginTx(ctx, nil)
	if err != nil {
		return Event{}, err
	}
	defer tx.Rollback()
	e, err := timelineReceipt(ctx, tx, id, lane, actor, a)
	if !errors.Is(err, sql.ErrNoRows) {
		return e, err
	}
	if s.now().UnixMilli() >= t.endMS {
		return Event{}, conflict("这条时间线的七天已经结束。")
	}
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return Event{}, err
	}
	// A client may resume a branch request, never a pre-fork request that
	// happened to use the same ID in the original world.
	var prior bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM events WHERE actor_id=?1 AND request_id=?2 AND id<=?3)
		OR EXISTS(SELECT 1 FROM bottle_receipts WHERE resident=?1 AND request=?2)`, actor, a.RequestID, t.Cursor).Scan(&prior); err != nil {
		return Event{}, err
	}
	if prior {
		return Event{}, conflict("此行动编号在存档点前已被使用，请创建新的请求。")
	}
	e, err = branch.actAs(ctx, tx, r, a, false)
	if err != nil {
		return Event{}, err
	}
	result, err := json.Marshal(e)
	if err != nil {
		return Event{}, err
	}
	digest := bottleDigest(a)
	_, err = tx.ExecContext(ctx, "INSERT INTO timeline_turns VALUES(?,?,?,?,?,?)", id, lane, actor, a.RequestID, digest[:], string(result))
	if err != nil {
		return Event{}, err
	}
	return e, tx.Commit()
}

func participantPositions(ctx context.Context, tx *sql.Tx, t Timeline) ([]Resident, error) {
	if len(t.Participants) == 0 {
		return []Resident{}, nil
	}
	args := make([]any, len(t.Participants))
	for i, actor := range t.Participants {
		args[i] = actor
	}
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(args)), ",")
	return queryResidents(ctx, tx, " WHERE id IN ("+placeholders+")", args...)
}

func archivedEvents(ctx context.Context, q timelineReader, t Timeline, lane string, after int64, latest bool) (Page, error) {
	order := "ASC LIMIT 101"
	if latest {
		order = "DESC LIMIT 50"
	}
	rows, err := q.QueryContext(ctx, "SELECT event FROM timeline_history WHERE experiment=? AND lane=? AND event_id>? ORDER BY event_id "+order, t.ID, lane, max(t.Cursor, after))
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	p := Page{Events: []Event{}, Cursor: max(t.Cursor, after)}
	for rows.Next() {
		var data string
		var e Event
		if err = rows.Scan(&data); err != nil {
			return p, err
		}
		if err = json.Unmarshal([]byte(data), &e); err != nil {
			return p, err
		}
		p.Events = append(p.Events, e)
	}
	if err = rows.Err(); err != nil {
		return p, err
	}
	if latest {
		slices.Reverse(p.Events)
	}
	if len(p.Events) > 100 {
		p.Events = p.Events[:100]
		p.HasMore = true
	}
	if len(p.Events) > 0 {
		p.Cursor = p.Events[len(p.Events)-1].ID
	}
	return p, nil
}

func (s *Store) compareLane(ctx context.Context, t Timeline, lane string) (TimelineLane, error) {
	d := TimelineLane{Events: []Event{}, Residents: []Resident{}}
	if t.State != "running" && t.State != "finished" {
		return d, nil
	}
	if t.archived {
		var positions string
		err := s.reader.QueryRowContext(ctx, `SELECT residents,(SELECT COUNT(*) FROM timeline_history WHERE experiment=?1 AND lane=?2)
			FROM timeline_positions WHERE experiment=?1 AND lane=?2`, t.ID, lane).Scan(&positions, &d.EventCount)
		if err != nil {
			return d, err
		}
		if err = json.Unmarshal([]byte(positions), &d.Residents); err != nil {
			return d, err
		}
		page, err := archivedEvents(ctx, s.reader, t, lane, t.Cursor, true)
		d.Events = page.Events
		return d, err
	}
	branch, err := s.openLane(t, lane)
	if err != nil {
		return d, err
	}
	tx, err := branch.reader.BeginTx(ctx, nil)
	if err != nil {
		return d, err
	}
	defer tx.Rollback()
	if d.Residents, err = participantPositions(ctx, tx, t); err != nil {
		return d, err
	}
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM events WHERE id>?", t.Cursor).Scan(&d.EventCount); err != nil {
		return d, err
	}
	d.Events, err = queryEvents(ctx, tx, " WHERE e.id>? ORDER BY e.id DESC LIMIT 50", t.Cursor)
	slices.Reverse(d.Events)
	return d, err
}

func (s *Store) CompareTimeline(ctx context.Context, id string) (TimelineComparison, error) {
	s.timelines.mu.Lock()
	defer s.timelines.mu.Unlock()
	var c TimelineComparison
	var err error
	if c.Timeline, err = s.timeline(ctx, s.reader, id); err != nil {
		return c, err
	}
	if c.A, err = s.compareLane(ctx, c.Timeline, "a"); err != nil {
		return c, err
	}
	c.B, err = s.compareLane(ctx, c.Timeline, "b")
	return c, err
}

func (s *Store) TimelineEvents(ctx context.Context, id, lane string, after int64) (Page, error) {
	if !validLane(lane) || after < 0 {
		return Page{}, invalid("请选择时间线和有效游标。")
	}
	s.timelines.mu.Lock()
	defer s.timelines.mu.Unlock()
	t, err := s.timeline(ctx, s.reader, id)
	if err != nil {
		return Page{}, err
	}
	if t.State != "running" && t.State != "finished" {
		return Page{Events: []Event{}}, nil
	}
	if t.archived {
		return archivedEvents(ctx, s.reader, t, lane, after, false)
	}
	branch, err := s.openLane(t, lane)
	if err != nil {
		return Page{}, err
	}
	return branch.Events(ctx, max(t.Cursor, after))
}
