package world

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

//go:embed genesis.sql
var genesis string

// Independent connection pools let observers read a WAL snapshot while a
// resident acts. Immediate write transactions serialize validation and commit.
type Store struct {
	reader, writer *sql.DB
	rules          worldRules
	epochMillis    int64
	daySeconds     int64
	now            func() time.Time
}

func Open(path string) (*Store, error) {
	return OpenWithDaySeconds(path, DefaultDaySeconds)
}

func OpenWithDaySeconds(path string, daySeconds int64) (*Store, error) {
	return openWorldClock(path, daySeconds, time.Now)
}

func openWorldClock(path string, daySeconds int64, now func() time.Time) (*Store, error) {
	if daySeconds < 1 || daySeconds > 366*86400 {
		return nil, errors.New("world day length must be between one second and one year")
	}
	if path == "" {
		return nil, errors.New("world database path is empty")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		return nil, err
	}
	file := url.URL{Scheme: "file", Path: abs}
	base := file.String() + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	writer, err := sql.Open("sqlite", base+"&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	writer.SetMaxOpenConns(1)
	reader, err := sql.Open("sqlite", base+"&mode=ro")
	if err != nil {
		writer.Close()
		return nil, err
	}
	reader.SetMaxOpenConns(4)
	s := &Store{reader: reader, writer: writer, daySeconds: daySeconds, now: now}
	if err = s.init(); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) init() error {
	var mode string
	if err := s.writer.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("cannot enable WAL: %s", mode)
	}
	tx, err := s.writer.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.Exec(genesis); err != nil {
		return err
	}
	s.rules, err = loadRules(tx, dayOneRules)
	if err != nil {
		return fmt.Errorf("loading world rules: %w", err)
	}
	if err = s.initSurvival(tx); err != nil {
		return fmt.Errorf("initializing survival: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return s.reader.Ping()
}

func (s *Store) Close() error { return errors.Join(s.reader.Close(), s.writer.Close()) }

var tokenPattern = regexp.MustCompile("^[0-9a-f]{64}$")
var identifierPattern = regexp.MustCompile("^[a-zA-Z0-9._-]{1,80}$")

func residentFor(ctx context.Context, tx *sql.Tx, token string) (Resident, error) {
	hash := sha256.Sum256([]byte(token))
	var r Resident
	err := tx.QueryRowContext(ctx, "SELECT id,name,location_id FROM residents WHERE token_hash=?", hash[:]).Scan(&r.ID, &r.Name, &r.LocationID)
	if errors.Is(err, sql.ErrNoRows) {
		return r, &InputError{"unauthorized", "居民凭证无效。"}
	}
	return r, err
}

func (s *Store) Join(ctx context.Context, token, name string) (Resident, error) {
	var r Resident
	if !tokenPattern.MatchString(token) {
		return r, invalid("请使用 32 字节随机数的小写十六进制编码作为居民凭证。")
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 32 || strings.ContainsFunc(name, unicode.IsControl) {
		return r, invalid("居民名字须为 1 至 32 个可显示字符。")
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	hash := sha256.Sum256([]byte(token))
	err = tx.QueryRowContext(ctx, "SELECT id,name,location_id FROM residents WHERE token_hash=?", hash[:]).Scan(&r.ID, &r.Name, &r.LocationID)
	if err == nil {
		if r.Name != name {
			return r, conflict("此凭证已关联另一名字。")
		}
		return r, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return r, err
	}
	var count int64
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM residents").Scan(&count); err != nil {
		return r, err
	}
	sites := s.rules.SpawnCycle
	r = Resident{ID: fmt.Sprintf("r-%d", count+1), Name: name, LocationID: sites[count%int64(len(sites))]}
	if _, err = tx.ExecContext(ctx, "INSERT INTO residents(id,name,location_id,token_hash) VALUES (?,?,?,?)", r.ID, r.Name, r.LocationID, hash[:]); err != nil {
		return r, err
	}
	at := s.now()
	clock := s.clockAt(at)
	if err = birthEcology(ctx, tx, r.ID, clock.Tick); err != nil {
		return r, err
	}
	placeName := s.rules.byID[r.LocationID].Name
	e := Event{Day: clock.Day, Type: "join", ActorID: r.ID, ActorName: r.Name, LocationID: r.LocationID, Text: "来到" + placeName + "。"}
	if err = s.insertEvent(ctx, tx, &e, nil, at); err != nil {
		return r, err
	}
	return r, tx.Commit()
}
