package world

import (
	"context"
	"database/sql"
	"encoding/json"
)

// Both branches are frozen by their original deadline. Copy only post-fork
// records in bounded pages so starting a new experiment doesn't duplicate the
// entire history or retain full dormant snapshots.
func (s *Store) archiveExpired(ctx context.Context, parent *sql.Tx, now int64) error {
	rows, err := parent.QueryContext(ctx, timelineSelect+" WHERE t.phase='running' AND t.end_ms<=?", now)
	if err != nil {
		return err
	}
	expired := []Timeline{}
	for rows.Next() {
		t, scanErr := s.scanTimeline(rows)
		if scanErr != nil {
			rows.Close()
			return scanErr
		}
		expired = append(expired, t)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, t := range expired {
		for _, lane := range []string{"a", "b"} {
			if err = s.archiveLane(ctx, parent, t, lane); err != nil {
				return err
			}
		}
		if _, err = parent.ExecContext(ctx, "UPDATE timelines SET phase='finished' WHERE id=?", t.ID); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) archiveLane(ctx context.Context, parent *sql.Tx, t Timeline, lane string) error {
	branch, err := s.openLane(t, lane)
	if err != nil {
		return err
	}
	// Wait for any last admitted write transaction to finish before sealing.
	tx, err := branch.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	residents, err := participantPositions(ctx, tx, t)
	if err != nil {
		return err
	}
	data, err := json.Marshal(residents)
	if err != nil {
		return err
	}
	if _, err = parent.ExecContext(ctx, "INSERT INTO timeline_positions VALUES(?,?,?)", t.ID, lane, string(data)); err != nil {
		return err
	}
	cursor := t.Cursor
	for {
		events, err := queryEvents(ctx, tx, " WHERE e.id>? ORDER BY e.id LIMIT 100", cursor)
		if err != nil {
			return err
		}
		for _, e := range events {
			data, err := json.Marshal(e)
			if err != nil {
				return err
			}
			if _, err = parent.ExecContext(ctx, "INSERT INTO timeline_history VALUES(?,?,?,?)", t.ID, lane, e.ID, string(data)); err != nil {
				return err
			}
			cursor = e.ID
		}
		if len(events) < 100 {
			break
		}
	}
	rows, err := tx.QueryContext(ctx, "SELECT resident,request_id,digest,result FROM timeline_turns WHERE experiment=? AND lane=?", t.ID, lane)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var resident, request, result string
		var digest []byte
		if err = rows.Scan(&resident, &request, &digest, &result); err != nil {
			return err
		}
		if _, err = parent.ExecContext(ctx, "INSERT INTO timeline_turns VALUES(?,?,?,?,?,?)", t.ID, lane, resident, request, digest, result); err != nil {
			return err
		}
	}
	return rows.Err()
}
