package world

import (
	"context"
	"database/sql"
	"time"
)

const DefaultDaySeconds int64 = 3600

// Tick counts whole local world hours from the first survival-enabled startup.
// Existing residents begin this era together and new residents join at the
// current tick. No polling or background job is required to advance time.
type Clock struct {
	Day        int64 `json:"day"`
	Hour       int64 `json:"hour"`
	Tick       int64 `json:"tick"`
	DaySeconds int64 `json:"day_seconds"`
	ElapsedMS  int64 `json:"elapsed_ms"` // Real milliseconds since the world clock started, sampled with Tick.
}

type Survival struct {
	Clock  Clock `json:"clock"`
	Cursor int64 `json:"cursor"`
	Ecology
	Society
}

func (s *Store) clockAt(at time.Time) Clock {
	millis := max(int64(0), at.UnixMilli()-s.epochMillis)
	tick := millis * 24 / (1000 * s.daySeconds)
	return Clock{Day: 1 + tick/24, Hour: tick % 24, Tick: tick, DaySeconds: s.daySeconds, ElapsedMS: millis}
}

func (s *Store) initSurvival(tx *sql.Tx) error {
	_, err := tx.Exec(`CREATE TABLE IF NOT EXISTS survival_clock (
 id INTEGER PRIMARY KEY CHECK(id=1), epoch_ms INTEGER NOT NULL, day_seconds INTEGER NOT NULL CHECK(day_seconds>0));
 CREATE TABLE IF NOT EXISTS survival_events (
 event_id INTEGER PRIMARY KEY REFERENCES events(id), day INTEGER NOT NULL, request_target TEXT NOT NULL,request_text TEXT NOT NULL);
 CREATE INDEX IF NOT EXISTS survival_events_by_day ON survival_events(day,event_id);`)
	if err != nil {
		return err
	}
	now := s.now()
	requested := s.daySeconds
	if _, err = tx.Exec("INSERT OR IGNORE INTO survival_clock VALUES(1,?,?)", now.UnixMilli(), requested); err != nil {
		return err
	}
	if err = tx.QueryRow("SELECT epoch_ms,day_seconds FROM survival_clock WHERE id=1").Scan(&s.epochMillis, &s.daySeconds); err != nil {
		return err
	}
	if err = initEcology(tx, s.rules.Locations, s.clockAt(now).Tick); err != nil {
		return err
	}
	if err = initSociety(tx); err != nil {
		return err
	}
	if requested == DefaultDaySeconds && s.daySeconds != requested {
		return s.adoptHourlyDays(tx, now)
	}
	return nil
}

// after and tick together identify a previous survival projection. A nil
// result is an unchanged representation, read on the same SQLite snapshot.
func (s *Store) ReadSurvival(ctx context.Context, after, tick *int64) (*Survival, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var cursor int64
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM events").Scan(&cursor); err != nil {
		return nil, err
	}
	clock := s.clockAt(s.now())
	if after != nil && tick != nil && *after == cursor && *tick == clock.Tick {
		return nil, nil
	}
	return s.survivalView(ctx, tx, nil, clock, cursor)
}

func (s *Store) survivalView(ctx context.Context, tx *sql.Tx, resident *Resident, clock Clock, cursor int64) (*Survival, error) {
	ec, err := ecologyView(ctx, tx, s.rules.Locations, resident, clock.Tick)
	if err != nil {
		return nil, err
	}
	soc, err := societyView(ctx, tx, resident)
	if err != nil {
		return nil, err
	}
	return &Survival{Clock: clock, Cursor: cursor, Ecology: ec, Society: soc}, nil
}
