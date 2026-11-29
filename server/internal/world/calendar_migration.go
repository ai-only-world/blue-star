package world

import (
	"database/sql"
	"time"
)

// Re-date the old accelerated calendar once, using the original epoch.
// Settle the ecological projections before changing their tick baseline.
func (s *Store) adoptHourlyDays(tx *sql.Tx, now time.Time) error {
	oldRate, oldTick := s.daySeconds, s.clockAt(now).Tick
	s.daySeconds = DefaultDaySeconds
	newTick := s.clockAt(now).Tick
	if _, err := tx.Exec(`UPDATE vitals SET
		hunger=min(100,hunger+2*max(0,?1-updated_tick)), thirst=min(100,thirst+3*max(0,?1-updated_tick)),
		energy=max(0,energy-max(0,?1-updated_tick)), updated_tick=?2 WHERE resident_id IN(SELECT id FROM living_residents)`, oldTick, newTick); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE resident_fates SET last_tick=min(?,last_tick*?/?) WHERE last_tick>=0 AND death IS NULL", newTick, oldRate, s.daySeconds); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE resource_patches SET available=min(capacity,available+
		max(0,?1/hours_per_unit-updated_tick/hours_per_unit)), updated_tick=?2`, oldTick, newTick); err != nil {
		return err
	}
	if err := carryLifeDeadlines(tx, 1+oldTick/24, 1+newTick/24, oldRate, s.daySeconds); err != nil {
		return err
	}
	if err := s.redateActions(tx, oldRate); err != nil {
		return err
	}
	if err := redateLifeEntries(tx, oldRate, s.daySeconds); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE agreements SET created_day=d.day FROM events e
		JOIN survival_events d ON d.event_id=e.id WHERE e.kind='propose_rule' AND e.target=agreements.id`); err != nil {
		return err
	}
	// Entries tied to actions use their exact re-dated receipt. Private notes
	// stored only an old day number, so use the beginning of that old day.
	const entry = `json_set(j.value,'$.day',coalesce(d.day,1+max(0,json_extract(j.value,'$.day')-1)*?1/?2))`
	const source = ` j LEFT JOIN survival_events d ON d.event_id=json_extract(j.value,'$.event_id') WHERE j.type='object'`
	if _, err := tx.Exec(`UPDATE pet_profiles SET save=json_set(save,
		'$.journal',json((SELECT json_group_array(`+entry+`) FROM json_each(save,'$.journal')`+source+`)),
		'$.keepsakes',json((SELECT json_group_object(j.key,`+entry+`) FROM json_each(save,'$.keepsakes')`+source+`))),
		revision=revision+1`, oldRate, s.daySeconds); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE survival_clock SET day_seconds=? WHERE id=1", s.daySeconds)
	return err
}

func (s *Store) redateActions(tx *sql.Tx, oldRate int64) error {
	// Common old rates (180 and 900 seconds) divide an hour exactly.
	if s.daySeconds%oldRate == 0 {
		_, err := tx.Exec("UPDATE survival_events SET day=1+(day-1)/? WHERE day>1", s.daySeconds/oldRate)
		return err
	}
	rows, err := tx.Query("SELECT e.id,e.at,d.day FROM events e JOIN survival_events d ON d.event_id=e.id ORDER BY e.id")
	if err != nil {
		return err
	}
	defer rows.Close()
	update, err := tx.Prepare("UPDATE survival_events SET day=? WHERE event_id=?")
	if err != nil {
		return err
	}
	defer update.Close()
	for rows.Next() {
		var id, oldDay int64
		var stamp string
		if err := rows.Scan(&id, &stamp, &oldDay); err != nil {
			return err
		}
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil {
			return err
		}
		if day := s.clockAt(at).Day; day != oldDay {
			if _, err := update.Exec(day, id); err != nil {
				return err
			}
		}
	}
	return rows.Err()
}
