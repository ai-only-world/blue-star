package world

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

func (s *Store) listBottles(ctx context.Context, tx *sql.Tx, where string, args ...any) ([]Bottle, error) {
	rows, err := tx.QueryContext(ctx, bottleSelect+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []Bottle{}
	tick := s.clockAt(s.now()).Tick
	for rows.Next() {
		b, err := s.scanBottle(rows, tick)
		if err != nil {
			return nil, err
		}
		result = append(result, b)
	}
	return result, rows.Err()
}
func (s *Store) nearbyBottles(ctx context.Context, tx *sql.Tx, r Resident) ([]Bottle, error) {
	list, err := s.listBottles(ctx, tx, "WHERE b.phase='afloat' ORDER BY b.rowid DESC")
	if err != nil {
		return nil, err
	}
	near := []Bottle{}
	for _, b := range list {
		if b.Place == r.LocationID {
			b.Item = nil
			near = append(near, b)
		}
	}
	return near, nil
}
func stops(ctx context.Context, tx *sql.Tx, id string) ([]BottleStop, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.name,s.place,s.day,s.verb FROM bottle_stops s JOIN residents r ON r.id=s.actor WHERE s.bottle=? ORDER BY s.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []BottleStop{}
	for rows.Next() {
		var s BottleStop
		if err = rows.Scan(&s.Name, &s.Place, &s.Day, &s.Verb); err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	return result, rows.Err()
}

// A late moderation verdict records where a note was written. It cannot
// move the bottle back to the writer's shore.
func (b *Bottle) journey() {
	floating := false
	visit := func(place string) {
		if len(b.Route) > 0 {
			last := b.Route[len(b.Route)-1]
			if last == place {
				return
			}
			from, to := slices.Index(river, last), slices.Index(river, place)
			if floating && from >= 0 && to > from {
				b.Route = append(b.Route, river[from+1:to]...)
			}
		}
		b.Route = append(b.Route, place)
	}
	for _, s := range b.Stops {
		switch s.Verb {
		case "bottle_cast", "bottle_release":
			visit(s.Place)
			floating = true
		case "bottle_pick", "bottle_carry":
			visit(s.Place)
			floating = false
		}
	}
	visit(b.Place)
}
func (s *Store) BottleRoutes(ctx context.Context) ([]Bottle, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	list, err := s.listBottles(ctx, tx, "WHERE b.phase IN ('afloat','held') ORDER BY b.rowid DESC LIMIT 100")
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].Item = nil
		if list[i].Stops, err = stops(ctx, tx, list[i].ID); err != nil {
			return nil, err
		}
		list[i].journey()
	}
	return list, nil
}
func (s *Store) BottleBook(ctx context.Context, token string, fresh bool) (BottleBook, error) {
	var book BottleBook
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return book, err
	}
	defer tx.Rollback()
	r, err := petResident(ctx, tx, token)
	if err != nil {
		return book, err
	}
	if book.Nearby, err = s.nearbyBottles(ctx, tx, r); err != nil {
		return book, err
	}
	book.Mine, err = s.listBottles(ctx, tx, "JOIN bottle_visitors v ON v.bottle=b.id WHERE v.resident=? AND b.phase<>'withdrawn' ORDER BY b.rowid DESC", r.ID)
	if err != nil {
		return book, err
	}
	for i := range book.Mine {
		b := &book.Mine[i]
		if b.Stops, err = stops(ctx, tx, b.ID); err != nil {
			return book, err
		}
		b.journey()
		rr, err := tx.QueryContext(ctx, `SELECT n.id,n.author,r.name,n.place,n.day,n.state,
   CASE WHEN n.state='hidden' THEN '' WHEN (n.author=?1 AND n.state<>'approved') OR (n.state='approved' AND ?3) THEN n.body ELSE '' END,
   CASE WHEN n.author=?1 THEN n.reason ELSE '' END FROM bottle_notes n JOIN residents r ON r.id=n.author
   WHERE n.bottle=?2 AND n.state<>'withdrawn' AND (n.author=?1 OR n.state IN ('approved','hidden')) ORDER BY n.rowid`, r.ID, b.ID, fresh)
		if err != nil {
			return book, err
		}
		for rr.Next() {
			var n BottleNote
			if err = rr.Scan(&n.ID, &n.Author, &n.Name, &n.Place, &n.Day, &n.State, &n.Body, &n.Reason); err != nil {
				rr.Close()
				return book, err
			}
			b.Notes = append(b.Notes, n)
		}
		err = rr.Err()
		rr.Close()
		if err != nil {
			return book, err
		}
	}
	return book, nil
}
func (s *Store) OperationsIdentity(ctx context.Context, token string) (Resident, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return Resident{}, err
	}
	defer tx.Rollback()
	return residentFor(ctx, tx, token)
}
func (s *Store) BottleIdentity(ctx context.Context, token string) (Resident, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return Resident{}, err
	}
	defer tx.Rollback()
	return petResident(ctx, tx, token)
}
func (s *Store) CanReport(ctx context.Context, actor, id string) (bool, error) {
	var ok bool
	err := s.reader.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM bottle_notes n JOIN bottle_visitors v ON v.bottle=n.bottle WHERE n.id=? AND v.resident=? AND n.state='approved')`, id, actor).Scan(&ok)
	return ok, err
}
func (s *Store) OperationsID() string { return s.operationsID }
func (s *Store) Roster(ctx context.Context) (map[string]any, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	residents, err := queryResidents(ctx, tx, "")
	if err != nil {
		return nil, err
	}
	roles := map[string][]string{}
	for _, r := range residents {
		roles[r.ID], err = residentRoles(ctx, tx, r.ID)
		if err != nil {
			return nil, err
		}
	}
	var latest string
	if err = tx.QueryRowContext(ctx, "SELECT coalesce(max(at),'') FROM events").Scan(&latest); err != nil {
		return nil, err
	}
	var pending int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM bottle_notes WHERE dirty=1").Scan(&pending); err != nil {
		return nil, err
	}
	return map[string]any{"world_id": s.operationsID, "residents": residents, "roles": roles, "clock": s.clockAt(s.now()), "latest": latest, "outbox": pending}, nil
}

type Submission struct {
	ID        string `json:"id"`
	Bottle    string `json:"bottle"`
	Author    string `json:"author"`
	Name      string `json:"name"`
	Place     string `json:"place"`
	Day       int64  `json:"day"`
	Body      string `json:"body"`
	Withdrawn bool   `json:"withdrawn"`
}
type SyncBatch struct {
	Notes  []Submission `json:"notes"`
	Cursor int64        `json:"cursor"`
}
type NoteChange struct {
	Seq    int64  `json:"seq"`
	ID     string `json:"id"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

func (s *Store) NoteBatch(ctx context.Context) (batch SyncBatch, err error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return batch, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, "SELECT cursor FROM bottle_sync").Scan(&batch.Cursor); err != nil {
		return batch, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT n.id,n.bottle,n.author,r.name,l.name,n.day,n.body,n.state='withdrawn' FROM bottle_notes n JOIN residents r ON r.id=n.author JOIN locations l ON l.id=n.place WHERE dirty=1 ORDER BY n.rowid LIMIT 50`)
	if err != nil {
		return batch, err
	}
	defer rows.Close()
	for rows.Next() {
		var n Submission
		if err = rows.Scan(&n.ID, &n.Bottle, &n.Author, &n.Name, &n.Place, &n.Day, &n.Body, &n.Withdrawn); err != nil {
			return batch, err
		}
		batch.Notes = append(batch.Notes, n)
	}
	return batch, rows.Err()
}
func (s *Store) AcceptChanges(ctx context.Context, batch SyncBatch, changes []NoteChange) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, n := range batch.Notes {
		if _, err = tx.ExecContext(ctx, "UPDATE bottle_notes SET dirty=0 WHERE id=? AND (state='withdrawn')=?", n.ID, n.Withdrawn); err != nil {
			return err
		}
	}
	cursor := batch.Cursor
	for _, c := range changes {
		if c.Seq <= cursor {
			return errors.New("out of order note decision")
		}
		cursor = c.Seq
		var previous, bottle, first string
		var r Resident
		var published bool
		err = tx.QueryRowContext(ctx, `SELECT n.state,n.bottle,b.first_note,r.id,r.name,n.place,n.published FROM bottle_notes n JOIN bottles b ON b.id=n.bottle JOIN residents r ON r.id=n.author WHERE n.id=?`, c.ID).Scan(&previous, &bottle, &first, &r.ID, &r.Name, &r.LocationID, &published)
		if err != nil {
			return err
		}
		if previous == "withdrawn" {
			continue
		}
		switch c.State {
		case "approved", "hidden", "returned", "review", "withdrawn":
		default:
			return errors.New("unknown note decision")
		}
		if _, err = tx.ExecContext(ctx, "UPDATE bottle_notes SET state=?,reason=?,published=published OR ? WHERE id=?", c.State, c.Reason, c.State == "approved", c.ID); err != nil {
			return err
		}
		if c.State != "approved" || published {
			continue
		}
		at := s.now()
		verb, label := "bottle_note", "给漂流瓶添了一张字条。"
		if first == c.ID {
			if _, err = tx.ExecContext(ctx, "UPDATE bottles SET phase='afloat',tick=? WHERE id=? AND phase='draft'", s.clockAt(at).Tick, bottle); err != nil {
				return err
			}
			verb, label = "bottle_cast", "把写好的漂流瓶放进了河里。"
		}
		if _, err = s.stopBottle(ctx, tx, r, bottle, verb, label, at); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE bottle_sync SET cursor=? WHERE singleton=1", cursor); err != nil {
		return err
	}
	return tx.Commit()
}

// Service writes also respect a resident's permanent life status. Status and
// archive reads continue to accept the original identity.
func (s *Store) CanAct(ctx context.Context, id string) error {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return requireLiving(ctx, tx, id)
}
