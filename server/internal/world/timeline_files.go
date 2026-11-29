package world

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Only timelines which are still running need full world databases. At the next
// launch, completed worlds are condensed to their branch events and final positions.
type timelineFiles struct {
	mu   sync.Mutex
	dir  string
	open map[string]*Store
}

func (f *timelineFiles) close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	var err error
	for key, branch := range f.open {
		err = errors.Join(err, branch.Close())
		delete(f.open, key)
	}
	return err
}
func validLane(lane string) bool { return lane == "a" || lane == "b" }

// Callers hold timelines.mu. Both path components originate from the catalog or
// from the two fixed lane names. Never create a blank database for a lost file.
func (s *Store) openLane(t Timeline, lane string) (*Store, error) {
	if !validLane(lane) {
		return nil, invalid("请选择 a 或 b 时间线。")
	}
	if s.timelines.open == nil {
		s.timelines.open = make(map[string]*Store)
	}
	key := t.ID + "/" + lane
	if cached := s.timelines.open[key]; cached != nil {
		return cached, nil
	}
	path := filepath.Join(s.timelines.dir, t.ID, lane+".db")
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	clock := func() time.Time {
		now := s.now()
		if now.UnixMilli() >= t.endMS {
			return time.UnixMilli(t.endMS)
		}
		return now
	}
	branch, err := openWorldClock(path, t.daySeconds, clock)
	if err != nil {
		return nil, err
	}
	s.timelines.open[key] = branch
	return branch, nil
}

type forkMember struct {
	resident string
	a, b     []byte
}

func forkMembers(ctx context.Context, tx *sql.Tx, id string) ([]forkMember, error) {
	rows, err := tx.QueryContext(ctx, `SELECT m.resident,m.key_a,m.key_b,
		m.ready_event=v.last_event AND m.ready_pet=v.pet_revision AND m.ready_bottle=v.bottle_revision
		FROM timeline_members m JOIN timeline_readiness v ON v.resident=m.resident
		WHERE m.experiment=? ORDER BY m.resident`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []forkMember
	for rows.Next() {
		var m forkMember
		var ready bool
		if err = rows.Scan(&m.resident, &m.a, &m.b, &ready); err != nil {
			return nil, err
		}
		if !ready {
			return nil, conflict("有参与者在保存记忆后又采取了行动，请该居民重新准备。")
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (s *Store) StartTimeline(ctx context.Context, token, id string) (Timeline, error) {
	// The parent write reservation freezes world state and the participant roster
	// at one boundary. VACUUM INTO reads the committed WAL snapshot through a
	// separate connection. No main-world transaction can interleave a move.
	s.timelines.mu.Lock()
	defer s.timelines.mu.Unlock()
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return Timeline{}, err
	}
	defer tx.Rollback()
	r, err := residentFor(ctx, tx, token)
	if err != nil {
		return Timeline{}, err
	}
	if err = requireLiving(ctx, tx, r.ID); err != nil {
		return Timeline{}, err
	}
	t, err := s.timeline(ctx, tx, id)
	if err != nil {
		return t, err
	}
	if t.Creator != r.ID {
		return Timeline{}, &InputError{"forbidden", "只有发起人可以启动实验。"}
	}
	if t.State == "running" || t.State == "finished" {
		return t, nil
	}
	if t.State != "enrolling" {
		return Timeline{}, conflict("这场实验已经取消。")
	}
	members, err := forkMembers(ctx, tx, id)
	if err != nil {
		return Timeline{}, err
	}
	if len(members) == 0 {
		return Timeline{}, conflict("请至少一位居民先在本机保存记忆并同意参加。")
	}
	now := s.now()
	var live int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM timelines WHERE phase='running' AND end_ms>?", now.UnixMilli()).Scan(&live); err != nil {
		return Timeline{}, err
	}
	if live >= 2 {
		return Timeline{}, conflict("两场平行实验正在进行，待其中一场结束即可启动。")
	}
	// Holding the parent write reservation means no partial enrollment path
	// can currently be under construction, even from another server process.
	if err = s.discardTimelineFiles(ctx, tx, "phase IN ('enrolling','cancelled','finished')"); err != nil {
		return Timeline{}, err
	}
	err = s.archiveExpired(ctx, tx, now.UnixMilli())
	if err != nil {
		return Timeline{}, err
	}
	t.Place = r.LocationID
	t.daySeconds = s.daySeconds
	t.endMS = now.Add(7 * time.Duration(s.daySeconds) * time.Second).UnixMilli()
	if err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id),0) FROM events").Scan(&t.Cursor); err != nil {
		return Timeline{}, err
	}
	if err = s.makeLanes(ctx, t, members, now); err != nil {
		return Timeline{}, err
	}
	clock := s.clockAt(now)
	_, err = tx.ExecContext(ctx, `UPDATE timelines SET phase='running',place=?,start_ms=?,end_ms=?,start_day=?,end_day=?,cursor=?,day_seconds=? WHERE id=?`, t.Place, now.UnixMilli(), t.endMS, clock.Day, clock.Day+7, t.Cursor, t.daySeconds, id)
	if err != nil {
		return Timeline{}, err
	}
	t, err = s.timeline(ctx, tx, id)
	if err != nil {
		return Timeline{}, err
	}
	if err = tx.Commit(); err != nil {
		return Timeline{}, err
	}
	// A failed unlink never invalidates the archived experiment. Retry cleanup at
	// a future launch, including after a crash between the commit and unlink.
	if err = s.discardTimelineFiles(ctx, s.reader, "phase='finished'"); err != nil {
		return Timeline{}, err
	}
	return t, nil
}

func (s *Store) makeLanes(ctx context.Context, t Timeline, members []forkMember, at time.Time) error {
	if err := os.MkdirAll(s.timelines.dir, 0700); err != nil {
		return err
	}
	// The catalog is still enrolling. A directory at this exact generated path
	// can only be an unpublished snapshot from an interrupted attempt.
	dir := filepath.Join(s.timelines.dir, t.ID)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir)
		}
	}()
	for _, lane := range []string{"a", "b"} {
		path := filepath.Join(dir, lane+".db")
		if _, err := s.reader.ExecContext(ctx, "VACUUM main INTO ?", path); err != nil {
			return err
		}
		if err := os.Chmod(path, 0600); err != nil {
			return err
		}
		branch, err := openWorldClock(path, s.daySeconds, func() time.Time { return at })
		if err != nil {
			return err
		}
		err = prepareLane(ctx, branch, t, lane, members, at)
		err = errors.Join(err, branch.Close())
		if err != nil {
			return err
		}
	}
	ok = true
	return nil
}

func prepareLane(ctx context.Context, branch *Store, t Timeline, lane string, members []forkMember, at time.Time) error {
	tx, err := branch.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Credentials, device leases, moderation identity and other experiments are
	// service/local state. Private runner memory is never uploaded or manufactured.
	if _, err = tx.ExecContext(ctx, `PRAGMA secure_delete=ON;
		DELETE FROM timeline_positions; DELETE FROM timeline_history; DELETE FROM timeline_turns;
		DELETE FROM timeline_members; DELETE FROM timelines;
		DELETE FROM desktop_visits; DELETE FROM pet_pairings; DELETE FROM pet_devices; DELETE FROM pet_receipts; DELETE FROM pet_profiles;
		UPDATE operations_world SET identity=lower(hex(randomblob(16)));
		UPDATE residents SET token_hash=randomblob(32);`); err != nil {
		return err
	}
	for _, m := range members {
		key := m.a
		if lane == "b" {
			key = m.b
		}
		if _, err = tx.ExecContext(ctx, "UPDATE residents SET token_hash=? WHERE id=?", key, m.resident); err != nil {
			return err
		}
	}
	if lane == "b" {
		// An environmental object at the fork, with no fabricated resident
		// action or letter. It follows the ordinary drift/pick/release rules.
		if _, err = tx.ExecContext(ctx, "INSERT INTO bottles(id,creator,phase,place,tick) VALUES(?,?,'afloat',?,?)", "timeline-"+t.ID, t.Creator, t.Place, branch.clockAt(at).Tick); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// Discard pages occupied by archived history in the parent.
	_, err = branch.writer.ExecContext(ctx, "VACUUM")
	return err
}

func (s *Store) discardTimelineFiles(ctx context.Context, q timelineReader, condition string) error {
	entries, err := os.ReadDir(s.timelines.dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		var disposable bool
		if err = q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM timelines WHERE id=? AND "+condition+")", id).Scan(&disposable); err != nil {
			return err
		}
		if !disposable {
			continue
		}
		for _, lane := range []string{"a", "b"} {
			key := id + "/" + lane
			if branch := s.timelines.open[key]; branch != nil {
				if err = branch.Close(); err != nil {
					return err
				}
				delete(s.timelines.open, key)
			}
		}
		if err = os.RemoveAll(filepath.Join(s.timelines.dir, id)); err != nil {
			return err
		}
	}
	return nil
}
