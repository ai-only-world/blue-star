package world

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

const eventSelect = `SELECT e.id,e.kind,e.actor_id,r.name,e.location_id,e.text,e.at,e.target,e.item_name
	FROM events e JOIN residents r ON r.id=e.actor_id`

type scanner interface{ Scan(...any) error }

func scanEvent(row scanner) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.Type, &e.ActorID, &e.ActorName, &e.LocationID, &e.Text, &e.At, &e.Target, &e.ItemName)
	return e, err
}

func queryEvents(ctx context.Context, tx *sql.Tx, suffix string, args ...any) ([]Event, error) {
	rows, err := tx.QueryContext(ctx, eventSelect+suffix, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := []Event{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

// readPage advances over unheard speech as well. The limit and high-water
// mark come from one read transaction, so arrivals during a poll cannot be lost.
func readPage(ctx context.Context, tx *sql.Tx, after int64, listener string) (Page, error) {
	var page Page
	if after < 0 {
		return page, invalid("游标不能为负数。")
	}
	suffix := " WHERE e.id>?"
	args := []any{after}
	if listener != "" {
		suffix = " JOIN heard h ON h.event_id=e.id WHERE h.resident_id=? AND e.id>?"
		args = []any{listener, after}
	}
	events, err := queryEvents(ctx, tx, suffix+" ORDER BY e.id LIMIT 101", args...)
	if err != nil {
		return page, err
	}
	if len(events) > 100 {
		return Page{Events: events[:100], Cursor: events[99].ID, HasMore: true}, nil
	}
	page.Events = events
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM events").Scan(&page.Cursor)
	return page, err
}

func queryLocations(ctx context.Context, tx *sql.Tx) ([]Location, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,name,description,x,y FROM locations ORDER BY reach")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	places := []Location{}
	for rows.Next() {
		var p Location
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.X, &p.Y); err != nil {
			return nil, err
		}
		places = append(places, p)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for i := range places {
		places[i].Exits = []string{}
		if i > 0 {
			places[i].Exits = append(places[i].Exits, places[i-1].ID)
		}
		if i+1 < len(places) {
			places[i].Exits = append(places[i].Exits, places[i+1].ID)
		}
	}
	return places, nil
}

func queryResidents(ctx context.Context, tx *sql.Tx, suffix string, args ...any) ([]Resident, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,name,location_id FROM residents "+suffix+" ORDER BY rowid", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	residents := []Resident{}
	for rows.Next() {
		var r Resident
		if err := rows.Scan(&r.ID, &r.Name, &r.LocationID); err != nil {
			return nil, err
		}
		residents = append(residents, r)
	}
	return residents, rows.Err()
}

func (s *Store) Snapshot(ctx context.Context) (Snapshot, error) {
	var snapshot Snapshot
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return snapshot, err
	}
	defer tx.Rollback()
	if snapshot.Locations, err = queryLocations(ctx, tx); err != nil {
		return snapshot, err
	}
	if snapshot.Residents, err = queryResidents(ctx, tx, ""); err != nil {
		return snapshot, err
	}
	if snapshot.Events, err = queryEvents(ctx, tx, " ORDER BY e.id DESC LIMIT 50"); err != nil {
		return snapshot, err
	}
	if len(snapshot.Events) > 0 {
		snapshot.Cursor = snapshot.Events[0].ID
		slices.Reverse(snapshot.Events)
	}
	return snapshot, nil
}

func (s *Store) Events(ctx context.Context, after int64) (Page, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	return readPage(ctx, tx, after, "")
}

func (s *Store) ResidentEvents(ctx context.Context, id string) (Page, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	events, err := queryEvents(ctx, tx, " WHERE e.actor_id=? ORDER BY e.id DESC LIMIT 50", id)
	if err != nil {
		return Page{}, err
	}
	page := Page{Events: events}
	if len(events) > 0 {
		page.Cursor = events[0].ID
		slices.Reverse(events)
	}
	return page, nil
}

func queryItems(ctx context.Context, tx *sql.Tx, where, id string) ([]Item, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,name FROM items WHERE "+where+" ORDER BY id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Item{}
	for rows.Next() {
		var item Item
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Store) Observe(ctx context.Context, token string, after int64) (Observation, error) {
	var o Observation
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return o, err
	}
	defer tx.Rollback()
	if o.Self, err = residentFor(ctx, tx, token); err != nil {
		return o, err
	}
	places, err := queryLocations(ctx, tx)
	if err != nil {
		return o, err
	}
	idx := slices.IndexFunc(places, func(p Location) bool { return p.ID == o.Self.LocationID })
	if idx < 0 {
		return o, errors.New("resident's location missing")
	}
	o.Location = places[idx]
	if o.Nearby, err = queryResidents(ctx, tx, " WHERE location_id=? AND id<>?", o.Location.ID, o.Self.ID); err != nil {
		return o, err
	}
	if o.Items, err = queryItems(ctx, tx, "location_id=?", o.Location.ID); err != nil {
		return o, err
	}
	if o.Inventory, err = queryItems(ctx, tx, "owner_id=?", o.Self.ID); err != nil {
		return o, err
	}
	page, err := readPage(ctx, tx, after, o.Self.ID)
	if err != nil {
		return o, err
	}
	o.Heard, o.Cursor, o.HasMore = page.Events, page.Cursor, page.HasMore
	return o, nil
}
