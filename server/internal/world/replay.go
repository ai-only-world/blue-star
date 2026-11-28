package world

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sort"
)

// FirstEncounterClip restores resident and item positions before the first
// event, plus the ordered record of actions. Its initial scene omits survival
// because historical bodies, resource patches and camps were not recorded.
type FirstEncounterClip struct {
	Initial          Snapshot `json:"initial"`
	Events           []Event  `json:"events"`
	EncounterEventID int64    `json:"encounter_event_id"`
	LocationID       string   `json:"location_id"`
	ResidentIDs      []string `json:"resident_ids"`
}

func sceneItems(ctx context.Context, tx *sql.Tx) ([]SceneItem, error) {
	rows, err := tx.QueryContext(ctx, "SELECT id,name,COALESCE(location_id,''),COALESCE(owner_id,'') FROM items ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []SceneItem{}
	for rows.Next() {
		var item SceneItem
		if err := rows.Scan(&item.ID, &item.Name, &item.LocationID, &item.OwnerID); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// Restore existence and position as of cursor. The outer range visits only
// residents born by then; the correlated lookup uses the actor's position index.
func residentsAt(ctx context.Context, tx *sql.Tx, cursor int64) ([]Resident, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.id, r.name,
		(SELECT p.location_id FROM events p WHERE p.actor_id = birth.actor_id
		 AND p.kind IN ('join','move') AND p.id <= ? ORDER BY p.id DESC LIMIT 1)
		FROM events birth JOIN residents r ON r.id = birth.actor_id
		WHERE birth.kind = 'join' AND birth.id <= ? ORDER BY birth.id`, cursor, cursor)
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

// Item genesis is pinned to this save. Per item only the latest preceding
// transfer matters, even when the encounter happened after years of history.
func (s *Store) itemsAt(ctx context.Context, tx *sql.Tx, cursor int64) ([]SceneItem, error) {
	items := make([]SceneItem, len(s.rules.Items))
	copy(items, s.rules.Items)
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	if cursor == 0 {
		return items, nil
	}
	for i := range items {
		var kind, actor, place string
		err := tx.QueryRowContext(ctx, `SELECT e.kind,CASE WHEN e.kind='give_item' THEN d.request_text ELSE e.actor_id END,e.location_id
			FROM events e LEFT JOIN survival_events d ON d.event_id=e.id
			WHERE e.target=? AND e.id<=? AND e.kind IN ('take','drop','give_item','bottle_pack','bottle_unpack') ORDER BY e.id DESC LIMIT 1`,
			items[i].ID, cursor).Scan(&kind, &actor, &place)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if kind == "bottle_pack" {
			items[i].OwnerID, items[i].LocationID = "", ""
			continue
		}
		if kind != "drop" {
			items[i].LocationID, items[i].OwnerID = "", actor
		} else {
			items[i].LocationID, items[i].OwnerID = place, ""
		}
	}
	return slices.DeleteFunc(items, func(i SceneItem) bool { return i.OwnerID == "" && i.LocationID == "" }), nil
}

// FirstEncounter locates the first speech with a witness, never a monologue.
// Window size limits cost and download size independently of world age.
func (s *Store) FirstEncounter(ctx context.Context) (*FirstEncounterClip, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var clip FirstEncounterClip
	err = tx.QueryRowContext(ctx, firstHeardEvent).Scan(&clip.EncounterEventID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	before, err := queryEvents(ctx, tx, " WHERE e.id < ? ORDER BY e.id DESC LIMIT 12", clip.EncounterEventID)
	if err != nil {
		return nil, err
	}
	slices.Reverse(before)
	after, err := queryEvents(ctx, tx, " WHERE e.id >= ? ORDER BY e.id LIMIT 17", clip.EncounterEventID)
	if err != nil {
		return nil, err
	}
	anchor := after[0]
	clip.Events = append(before, after...)
	clip.LocationID = anchor.LocationID
	clip.ResidentIDs = []string{anchor.ActorID}
	rows, err := tx.QueryContext(ctx, "SELECT resident_id FROM heard WHERE event_id=? ORDER BY resident_id", anchor.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		clip.ResidentIDs = append(clip.ResidentIDs, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	state := &clip.Initial
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM events WHERE id<?", clip.Events[0].ID).Scan(&state.Cursor)
	if err != nil {
		return nil, err
	}
	state.Locations, state.Events = s.rules.Locations, []Event{}
	if state.Residents, err = residentsAt(ctx, tx, state.Cursor); err != nil {
		return nil, err
	}
	if state.Items, err = s.itemsAt(ctx, tx, state.Cursor); err != nil {
		return nil, err
	}
	return &clip, nil
}
