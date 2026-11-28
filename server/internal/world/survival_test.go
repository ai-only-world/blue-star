package world

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func TestSurvivalClockAndConditionalReadAcrossRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "world.sqlite")
	start := time.Unix(1800000000, 0)
	now := start
	open := func(rate int64) *Store {
		t.Helper()
		s, err := openWorldClock(path, rate, func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open(24)
	join(t, s, alder)
	first, err := s.ReadSurvival(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if first.Clock.Day != 1 || first.Clock.Tick != 0 || first.Cursor != 1 {
		t.Fatalf("unexpected first revision: %+v", first)
	}
	now = start.Add(375 * time.Millisecond)
	view, err := s.ReadSurvival(ctx, nil, nil)
	if err != nil || view.Clock.Tick != 0 || view.Clock.ElapsedMS != 375 {
		t.Fatalf("lost sub-hour time: %+v, %v", view, err)
	}
	view, err = s.ReadSurvival(ctx, &first.Cursor, &first.Clock.Tick)
	if err != nil || view != nil {
		t.Fatalf("unchanged revision: %+v %v", view, err)
	}
	now = start.Add(time.Second)
	view, err = s.ReadSurvival(ctx, &first.Cursor, &first.Clock.Tick)
	if err != nil || view == nil || view.Clock.Hour != 1 || view.Cursor != first.Cursor {
		t.Fatalf("one hour, same cursor: %+v %v", view, err)
	}
	said := act(t, s, alder, Action{RequestID: "speak", Type: "say", Text: "等河水退。"})
	changed, err := s.ReadSurvival(ctx, &view.Cursor, &view.Clock.Tick)
	if err != nil || changed == nil || changed.Cursor != said.ID || changed.Clock.Tick != view.Clock.Tick {
		t.Fatalf("one action, same hour: %+v %v", changed, err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	now = start.Add(49 * time.Second)
	s = open(900)
	defer s.Close()
	after := observe(t, s, alder, 0)
	if after.Survival.Clock != (Clock{Day: 3, Hour: 1, Tick: 49, DaySeconds: 24, ElapsedMS: 49000}) {
		t.Fatalf("clock did not survive idle/restart: %+v", after.Survival.Clock)
	}
	replayed := act(t, s, alder, Action{RequestID: "speak", Type: "say", Text: "等河水退。"})
	if replayed != said || replayed.Day != 1 {
		t.Fatalf("replayed event moved days: %+v", replayed)
	}
	fresh := act(t, s, alder, Action{RequestID: "speak-again", Type: "say", Text: "今天是第三天。"})
	if fresh.Day != 3 {
		t.Fatalf("wrong new event date: %+v", fresh)
	}
}

// Create a first-day database with unmodified identities, event payloads and
// an old request ID, then open it with the survival engine.
func TestSurvivalMigrationRetainsFirstDayActionReceipt(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "original.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec(genesis); err != nil {
		t.Fatal(err)
	}
	if _, err = loadRules(tx, dayOneRules); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256([]byte(alder))
	if _, err = tx.Exec("INSERT INTO residents VALUES ('r-1','原',?,'shoal')", h[:]); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(`INSERT INTO events(kind,actor_id,location_id,text,at,request_id) VALUES
 ('join','r-1','shoal','来到卵石浅滩。','2025-11-20T12:00:00Z',NULL),
 ('say','r-1','shoal','你好。','2025-11-20T12:01:00Z','historic-id')`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	s := openWorld(t, path)
	defer s.Close()
	o := observe(t, s, alder, 0)
	if o.Survival.Clock.Day != 1 || o.Self.ID != "r-1" || len(o.Survival.Bodies) != 1 {
		t.Fatalf("legacy resident not initialized: %+v", o)
	}
	retried := act(t, s, alder, Action{RequestID: "historic-id", Type: "say", Text: "你好。"})
	if retried.ID != 2 || retried.Day != 0 {
		t.Fatalf("historic record changed: %+v", retried)
	}
	chapters, err := s.Chronicle(ctx, "arrival")
	if err != nil || len(chapters) != 1 || chapters[0].Day != 1 || chapters[0].HumanDay != 1 ||
		len(chapters[0].Events) != 1 || chapters[0].Events[0].Day != 1 {
		t.Fatalf("pre-clock arrival missing from the first chronicle day: %+v, %v", chapters, err)
	}
	calendar, err := s.ChronicleCalendar(ctx, 1, 2)
	if err != nil || calendar.Activity[1] != 2 {
		t.Fatalf("legacy opening records missing from calendar: %+v, %v", calendar, err)
	}
	page, err := s.EventHistory(ctx, HistoryFilter{Day: 1}, nil, nil)
	if err != nil || len(page.Events) != 2 || page.Events[1].Day != 1 || page.Events[1].ID != retried.ID {
		t.Fatalf("legacy opening records missing from daily history: %+v, %v", page, err)
	}
	_, err = s.Act(ctx, alder, Action{RequestID: "historic-id", Type: "say", Text: "不同的内容"})
	wantErrorCode(t, err, "conflict")
}

func TestGiftReceiptComparesBothRecipientAndGood(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "world.sqlite"))
	defer s.Close()
	sender := join(t, s, alder)
	recipient := join(t, s, birch)
	act(t, s, birch, Action{RequestID: "meet", Type: "move", Target: sender.LocationID})
	act(t, s, alder, Action{RequestID: "pick", Type: "gather", Target: "wood"})

	gift := Action{RequestID: "share", Type: "give", Target: recipient.ID, Text: "wood"}
	receipt := act(t, s, alder, gift)
	if retry := act(t, s, alder, gift); retry != receipt {
		t.Fatalf("gift retried with different receipt: %+v", retry)
	}
	for _, changed := range []Action{
		{RequestID: gift.RequestID, Type: gift.Type, Target: recipient.ID, Text: "berries"},
		{RequestID: gift.RequestID, Type: gift.Type, Target: sender.ID, Text: "wood"},
	} {
		_, err := s.Act(context.Background(), alder, changed)
		wantErrorCode(t, err, "conflict")
	}
	got := observe(t, s, birch, 0).Survival.Packs
	if len(got) != 1 || got[0].Goods["wood"] != 1 {
		t.Fatalf("expected exactly one transferred wood: %+v", got)
	}
}
