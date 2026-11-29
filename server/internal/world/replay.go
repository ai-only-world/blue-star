package world

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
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
	// Sealed transfers omit their individual items from the public event.
	// These frames contain only the ordinary scene visible after each transfer.
	ItemFrames map[int64][]SceneItem `json:"item_frames,omitempty"`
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
		WHERE birth.kind = 'join' AND birth.id <= ? AND NOT EXISTS(SELECT 1 FROM resident_fates f WHERE f.resident=r.id AND f.death<=?) ORDER BY birth.id`, cursor, cursor, cursor)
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

// Start with the saved genesis and all objects made by this cursor. An item
// may have left the ordinary inventory since then, even permanently. Read its
// last public transfer or sealed custody change without consulting current stock.
func (s *Store) itemsAt(ctx context.Context, tx *sql.Tx, cursor int64) ([]SceneItem, error) {
	items := append([]SceneItem{}, s.rules.Items...)
	rows, err := tx.QueryContext(ctx, `SELECT target,item_name FROM events
		WHERE kind IN ('work_make','work_reproduce') AND id<=?`, cursor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item SceneItem
		if err = rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(items, func(a, b SceneItem) int { return cmp.Compare(a.ID, b.ID) })
	if cursor == 0 {
		return items, nil
	}
	latest, err := tx.PrepareContext(ctx, `WITH public_move AS (
		SELECT e.id AS seq,
			CASE WHEN e.kind='give_item' THEN d.request_text
			     WHEN e.kind IN ('bottle_pack','work_dismantle','drop') THEN '' ELSE e.actor_id END AS owner,
			CASE WHEN e.kind='drop' THEN e.location_id ELSE '' END AS place
		FROM events e LEFT JOIN survival_events d ON d.event_id=e.id
		WHERE e.target=?1 AND e.id<=?2
			AND e.kind IN ('take','drop','give_item','bottle_pack','bottle_unpack','work_make','work_reproduce','work_dismantle','shop_serve')
			AND (e.kind<>'shop_serve' OR e.item_name<>'')
		ORDER BY e.id DESC LIMIT 1
	), sealed_move AS (
		SELECT e.id AS seq,m.owner,'' AS place FROM keepsake_item_moves m JOIN events e
		  ON e.actor_id=m.actor AND e.request_id=m.request_id WHERE m.item=?1 AND e.id<=?2
		ORDER BY e.id DESC LIMIT 1
	)
	SELECT owner,place FROM (
		SELECT seq,owner,place FROM public_move
		UNION ALL
		SELECT seq,owner,place FROM sealed_move
	) ORDER BY seq DESC LIMIT 1`)
	if err != nil {
		return nil, err
	}
	defer latest.Close()
	for i := range items {
		item := &items[i]
		var owner, place string
		err := latest.QueryRowContext(ctx, item.ID, cursor).Scan(&owner, &place)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		item.OwnerID, item.LocationID = owner, place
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
	for _, event := range clip.Events {
		switch event.Type {
		case "gift_add", "gift_open", "riddle_hide", "riddle_solve", "letter_seal", "letter_interpret", "legacy_seal", "legacy_recall", "legacy_claim", "vital_death":
			frame, err := s.itemsAt(ctx, tx, event.ID)
			if err != nil {
				return nil, err
			}
			if clip.ItemFrames == nil {
				clip.ItemFrames = make(map[int64][]SceneItem)
			}
			clip.ItemFrames[event.ID] = frame
		}
	}
	return &clip, nil
}
