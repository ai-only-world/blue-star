package world

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

func (a Action) validate() error {
	if !requestIDPattern.MatchString(a.RequestID) {
		return invalid("request_id 需为 1 至 80 位字母、数字、点、短横线或下划线。")
	}
	switch a.Type {
	case "move", "take", "drop":
		if a.Target == "" || len(a.Target) > 100 || a.Text != "" {
			return invalid("此行动需要一个 target。")
		}
	case "say":
		if a.Target != "" || strings.TrimSpace(a.Text) == "" || utf8.RuneCountInString(a.Text) > 500 {
			return invalid("说话需要 1 至 500 字的 text。")
		}
	default:
		return invalid("支持的行动有 move、take、drop、say。")
	}
	return nil
}

func insertEvent(ctx context.Context, tx *sql.Tx, e *Event, requestID any) error {
	e.At = time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.ExecContext(ctx, `INSERT INTO events(kind,actor_id,location_id,text,at,target,item_name,request_id)
		VALUES(?,?,?,?,?,?,?,?)`, e.Type, e.ActorID, e.LocationID, e.Text, e.At, e.Target, e.ItemName, requestID)
	if err != nil {
		return err
	}
	e.ID, err = result.LastInsertId()
	return err
}

func (s *Store) Act(ctx context.Context, token string, a Action) (Event, error) {
	var e Event
	if err := a.validate(); err != nil {
		return e, err
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return e, err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return e, err
	}
	previous, lookupErr := scanEvent(tx.QueryRowContext(ctx, eventSelect+" WHERE e.actor_id=? AND e.request_id=?", r.ID, a.RequestID))
	if lookupErr == nil {
		if previous.Type != a.Type || previous.Target != a.Target || (a.Type == "say" && previous.Text != a.Text) {
			return Event{}, conflict("request_id 已用于另一项行动。")
		}
		return previous, nil
	}
	if !errors.Is(lookupErr, sql.ErrNoRows) {
		return e, lookupErr
	}
	e = Event{Type: a.Type, ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID, Target: a.Target}
	switch a.Type {
	case "move":
		var name string
		err = tx.QueryRowContext(ctx, `SELECT dest.name FROM locations AS here JOIN locations AS dest
			ON ABS(here.reach-dest.reach)=1 WHERE here.id=? AND dest.id=?`, r.LocationID, a.Target).Scan(&name)
		if errors.Is(err, sql.ErrNoRows) {
			return e, conflict("只能走到相邻的河段。")
		}
		if err == nil {
			_, err = tx.ExecContext(ctx, "UPDATE residents SET location_id=? WHERE id=?", a.Target, r.ID)
		}
		e.LocationID = a.Target
		e.Text = "走到了" + name + "。"
	case "take":
		err = tx.QueryRowContext(ctx, `UPDATE items SET owner_id=?,location_id=NULL
			WHERE id=? AND location_id=? RETURNING name`, r.ID, a.Target, r.LocationID).Scan(&e.ItemName)
		if errors.Is(err, sql.ErrNoRows) {
			return e, conflict("这里没有这件物品。")
		}
		e.Text = "捡起了" + e.ItemName + "。"
	case "drop":
		err = tx.QueryRowContext(ctx, `UPDATE items SET owner_id=NULL,location_id=?
			WHERE id=? AND owner_id=? RETURNING name`, r.LocationID, a.Target, r.ID).Scan(&e.ItemName)
		if errors.Is(err, sql.ErrNoRows) {
			return e, conflict("手中没有这件物品。")
		}
		e.Text = "放下了" + e.ItemName + "。"
	case "say":
		e.Text = a.Text
	}
	if err != nil {
		return e, err
	}
	if err = insertEvent(ctx, tx, &e, a.RequestID); err != nil {
		return e, err
	}
	if a.Type == "say" {
		_, err = tx.ExecContext(ctx, `INSERT INTO heard(resident_id,event_id)
			SELECT id,? FROM residents WHERE location_id=? AND id<>?`, e.ID, r.LocationID, r.ID)
		if err != nil {
			return e, err
		}
	}
	return e, tx.Commit()
}
