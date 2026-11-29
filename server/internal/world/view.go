package world

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
)

const eventSelect = `SELECT e.id,e.kind,e.actor_id,r.name,e.location_id,e.text,e.at,e.target,e.item_name,COALESCE(details.day,0),CASE WHEN e.kind='give_item' THEN details.request_text ELSE '' END
	FROM events e JOIN residents r ON r.id=e.actor_id LEFT JOIN survival_events details ON details.event_id=e.id`

type scanner interface{ Scan(...any) error }

func scanEvent(row scanner) (Event, error) {
	var e Event
	err := row.Scan(&e.ID, &e.Type, &e.ActorID, &e.ActorName, &e.LocationID, &e.Text, &e.At, &e.Target, &e.ItemName, &e.Day, &e.RecipientID)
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
	snapshot.Locations = s.rules.Locations
	if snapshot.Items, err = sceneItems(ctx, tx); err != nil {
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
	snapshot.Survival, err = s.survivalView(ctx, tx, nil, s.clockAt(s.now()), snapshot.Cursor)
	return snapshot, err
}

func (s *Store) Events(ctx context.Context, after int64) (Page, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return Page{}, err
	}
	defer tx.Rollback()
	return readPage(ctx, tx, after, "")
}

type HistoryFilter struct {
	ActorID string
	Day     int64
}

// EventHistory returns chronological rows on either side of an exclusive cursor.
// Without a cursor, it returns the most recent page.
func (s *Store) EventHistory(ctx context.Context, filter HistoryFilter, before, after *int64) (Page, error) {
	var page Page
	var predicates []string
	var args []any
	if filter.ActorID != "" {
		predicates = append(predicates, "e.actor_id=?")
		args = append(args, filter.ActorID)
	}
	eventID := "e.id"
	if filter.Day == 1 {
		predicates = append(predicates, "COALESCE(details.day,1)=1")
	} else if filter.Day > 1 {
		predicates = append(predicates, "details.day=?")
		args = append(args, filter.Day)
		eventID = "details.event_id"
	}
	bound, predicate, order := before, eventID+"<?", " ORDER BY "+eventID+" DESC"
	if after != nil {
		bound, predicate, order = after, eventID+">?", " ORDER BY "+eventID+" ASC"
	}
	if bound != nil {
		if *bound < 0 {
			return page, invalid("游标不能为负数。")
		}
		predicates = append(predicates, predicate)
		args = append(args, *bound)
		page.Cursor = *bound
	}
	where := ""
	if len(predicates) > 0 {
		where = " WHERE " + strings.Join(predicates, " AND ")
	}
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	events, err := queryEvents(ctx, tx, where+order+" LIMIT 51", args...)
	if err != nil {
		return page, err
	}
	if len(events) > 50 {
		events = events[:50]
		page.HasMore = true
	}
	if after == nil {
		slices.Reverse(events)
	}
	if filter.Day == 1 {
		for i := range events {
			events[i].Day = 1
		}
	}
	page.Events = events
	if len(events) > 0 {
		page.Cursor = events[0].ID
		if before == nil {
			page.Cursor = events[len(events)-1].ID
		}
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
	return s.observeResident(ctx, tx, o.Self, after)
}

func (s *Store) observeResident(ctx context.Context, tx *sql.Tx, r Resident, after int64) (Observation, error) {
	o := Observation{Self: r}
	var err error
	place, ok := s.rules.byID[r.LocationID]
	if !ok {
		return o, errors.New("resident's location missing")
	}
	o.Location = place
	page, err := readPage(ctx, tx, after, o.Self.ID)
	if err != nil {
		return o, err
	}
	o.Heard, o.Cursor, o.HasMore = page.Events, page.Cursor, page.HasMore
	// The heard cursor may stop at the first page while the scene and
	// survival state already describe the latest committed world revision.
	revision := page.Cursor
	if page.HasMore {
		if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM events").Scan(&revision); err != nil {
			return o, err
		}
	}
	clock := s.clockAt(s.now())
	o.Survival, err = s.survivalView(ctx, tx, &o.Self, clock, revision)
	if err != nil {
		return o, err
	}
	if v := o.Survival.Bodies[0].Vital; v != nil && v.Status == "deceased" {
		o.Nearby = []Resident{}
		o.Items = []Item{}
		o.Inventory = []Item{}
		o.Life = LifeView{Entries: []LifeEntry{}, Choices: []LifeChoice{}}
		return o, nil
	}
	if o.Bottles, err = s.nearbyBottles(ctx, tx, r); err != nil {
		return o, err
	}
	if o.Nearby, err = queryResidents(ctx, tx, " WHERE location_id=? AND id<>? AND id IN(SELECT id FROM living_residents)", o.Location.ID, o.Self.ID); err != nil {
		return o, err
	}
	if o.Items, err = queryItems(ctx, tx, "location_id=?", o.Location.ID); err != nil {
		return o, err
	}
	if o.Inventory, err = queryItems(ctx, tx, "owner_id=?", o.Self.ID); err != nil {
		return o, err
	}
	if o.Life, err = readLife(ctx, tx, &o.Self, clock); err != nil {
		return o, err
	}
	s.addRiverbankChoices(&o)
	if err = careChoices(ctx, tx, &o, clock); err != nil {
		return o, err
	}
	return o, nil
}
