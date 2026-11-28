package world

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
)

type ChronicleChapter struct {
	Key      string  `json:"key"`
	Title    string  `json:"title"`
	Summary  string  `json:"summary"`
	Place    string  `json:"place"`
	Day      int64   `json:"day"`
	HumanDay int64   `json:"human_day"`
	At       string  `json:"at"`
	EventID  int64   `json:"event_id"`
	Events   []Event `json:"events,omitempty"`
}

type ChronicleCalendar struct {
	Clock    Clock              `json:"clock"`
	Chapters []ChronicleChapter `json:"chapters"`
	Activity map[int64]int64    `json:"activity"` // Public action counts in the requested range, keyed by Blue Star day.
}

const firstHeardEvent = "SELECT e.id FROM events e WHERE e.kind='say' AND EXISTS (SELECT 1 FROM heard h WHERE h.event_id=e.id) ORDER BY e.id LIMIT 1"

var valleyChapters = []struct {
	key, title, anchor string
	args               []any
}{
	{"arrival", "初到河岸", "SELECT id FROM events WHERE kind='join' ORDER BY id LIMIT 1", nil},
	{"encounter", "一句话有了听众", firstHeardEvent, nil},
	{"camp", "河边有了营地", `SELECT MAX(id) FROM events WHERE kind='build'
		GROUP BY location_id HAVING COUNT(*)>=? ORDER BY MAX(id) LIMIT 1`, []any{shelterCost}},
	{"agreement", "部落的第一条约定", "SELECT id FROM events WHERE kind='propose_rule' ORDER BY id LIMIT 1", nil},
}

// An empty key reads only the outline. A chapter and its sources are read on
// the same SQLite snapshot, including for saves created before the chronicle.
func (s *Store) Chronicle(ctx context.Context, key string) ([]ChronicleChapter, error) {
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	return s.chronicleChapters(ctx, tx, key)
}

func (s *Store) ChronicleCalendar(ctx context.Context, from, through int64) (ChronicleCalendar, error) {
	var calendar ChronicleCalendar
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		return calendar, err
	}
	defer tx.Rollback()
	calendar.Clock = s.clockAt(s.now())
	calendar.Chapters, err = s.chronicleChapters(ctx, tx, "")
	if err != nil {
		return calendar, err
	}
	// Every dated receipt belongs to one public event. The difference counts
	// opening records from before the clock existed; these belong to day one.
	rows, err := tx.QueryContext(ctx, `SELECT day, COUNT(*) FROM survival_events
		WHERE day BETWEEN ?1 AND ?2 GROUP BY day
		UNION ALL SELECT 1, (SELECT COUNT(*) FROM events) - (SELECT COUNT(*) FROM survival_events) WHERE ?1=1`, from, through)
	if err != nil {
		return calendar, err
	}
	defer rows.Close()
	calendar.Activity = make(map[int64]int64)
	for rows.Next() {
		var day, count int64
		if err := rows.Scan(&day, &count); err != nil {
			return calendar, err
		}
		calendar.Activity[day] += count
	}
	return calendar, rows.Err()
}

func (s *Store) chronicleChapters(ctx context.Context, tx *sql.Tx, key string) ([]ChronicleChapter, error) {
	chapters := []ChronicleChapter{}
	for _, def := range valleyChapters {
		if key != "" && key != def.key {
			continue
		}
		event, err := scanEvent(tx.QueryRowContext(ctx, eventSelect+" WHERE e.id=("+def.anchor+")", def.args...))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		day := max(int64(1), event.Day) // The pre-clock opening records belong to Blue Star's first day.
		ch := ChronicleChapter{Key: def.key, Title: def.title, Day: day, HumanDay: 1 + (day-1)*s.daySeconds/86400, At: event.At,
			EventID: event.ID, Place: s.rules.byID[event.LocationID].Name}
		ch.Summary, err = chapterSummary(ctx, tx, event, ch.Place)
		if err != nil {
			return nil, err
		}
		if key != "" {
			ch.Events, err = chapterEvents(ctx, tx, event)
			if err != nil {
				return nil, err
			}
			for i := range ch.Events {
				ch.Events[i].Day = max(int64(1), ch.Events[i].Day)
			}
		}
		chapters = append(chapters, ch)
	}
	slices.SortFunc(chapters, func(a, b ChronicleChapter) int { return cmp.Compare(a.EventID, b.EventID) })
	return chapters, nil
}

func chapterSummary(ctx context.Context, tx *sql.Tx, e Event, place string) (string, error) {
	switch e.Type {
	case "join":
		return e.ActorName + "来到" + place + "，成为河谷的第一位居民。", nil
	case "say":
		rows, err := tx.QueryContext(ctx, `SELECT r.name FROM heard h JOIN residents r ON r.id=h.resident_id
			WHERE h.event_id=? ORDER BY h.resident_id LIMIT 4`, e.ID)
		if err != nil {
			return "", err
		}
		defer rows.Close()
		var names []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return "", err
			}
			names = append(names, name)
		}
		if err := rows.Err(); err != nil {
			return "", err
		}
		listeners := strings.Join(names, "、")
		if len(names) > 3 {
			listeners = strings.Join(names[:3], "、") + "等居民"
		}
		return "在" + place + "，" + listeners + "听见了" + e.ActorName + "说的话。", nil
	case "build":
		return e.ActorName + "添上最后一份木材，河谷的第一座营地在" + place + "落成。", nil
	case "propose_rule":
		var name string
		err := tx.QueryRowContext(ctx, `SELECT t.name FROM agreements a JOIN tribes t ON t.id=a.tribe_id
			WHERE a.id=?`, e.Target).Scan(&name)
		return e.ActorName + "为「" + name + "」部落提出了第一条约定。", err
	}
	return "", errors.New("unknown chronicle milestone")
}

func chapterEvents(ctx context.Context, tx *sql.Tx, e Event) ([]Event, error) {
	switch e.Type {
	case "join":
		return queryEvents(ctx, tx, " WHERE e.actor_id=? AND e.kind IN ('join','move') ORDER BY e.id LIMIT 3", e.ActorID)
	case "say":
		// Include the next words a witness spoke back within earshot, before
		// either resident left. A later reunion is a different encounter.
		reply, err := queryEvents(ctx, tx, ` JOIN heard h ON h.event_id=e.id
			WHERE e.kind='say' AND h.resident_id=? AND h.event_id>? AND h.event_id<=COALESCE(
				(SELECT MIN(id) FROM events WHERE actor_id=? AND kind IN ('join','move') AND id>?), (SELECT MAX(id) FROM events))
			AND e.location_id=? AND EXISTS (SELECT 1 FROM heard WHERE event_id=? AND resident_id=e.actor_id)
			AND NOT EXISTS (SELECT 1 FROM events m WHERE m.actor_id=e.actor_id AND m.kind IN ('join','move') AND m.id>? AND m.id<e.id)
			ORDER BY h.event_id LIMIT 1`, e.ActorID, e.ID, e.ActorID, e.ID, e.LocationID, e.ID, e.ID)
		return append([]Event{e}, reply...), err
	case "build":
		return queryEvents(ctx, tx, " WHERE e.kind='build' AND e.location_id=? AND e.id<=? ORDER BY e.id", e.LocationID, e.ID)
	case "propose_rule":
		// Keep the founding, proposal and the first/latest change of each kind.
		// If the author withdraws the rule, that is its final change.
		return queryEvents(ctx, tx, ` WHERE e.id IN (?,
			(SELECT MIN(id) FROM events WHERE kind='found_tribe' AND target=(SELECT tribe_id FROM agreements WHERE id=?)),
			(SELECT MIN(id) FROM events WHERE kind='endorse_rule' AND target=?),
			(SELECT MAX(id) FROM events WHERE kind='endorse_rule' AND target=?),
			(SELECT MIN(id) FROM events WHERE kind='withdraw_rule' AND target=?),
			(SELECT MAX(id) FROM events WHERE kind='withdraw_rule' AND target=?)) ORDER BY e.id`,
			e.ID, e.Target, e.Target, e.Target, e.Target, e.Target)
	}
	return nil, errors.New("unknown chronicle milestone")
}
