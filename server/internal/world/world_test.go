package world

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

var (
	alder = strings.Repeat("a", 64)
	birch = strings.Repeat("b", 64)
)

func openWorld(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func join(t *testing.T, s *Store, token string) Resident {
	t.Helper()
	ctx := context.Background()
	onboarding, err := s.Onboard(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if len(onboarding.Names) == 0 {
		t.Fatal("new resident needs an available name")
	}
	r, err := s.Join(ctx, token, onboarding.Names[0])
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func observe(t *testing.T, s *Store, token string, after int64) Observation {
	t.Helper()
	o, err := s.Observe(context.Background(), token, after)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func act(t *testing.T, s *Store, token string, a Action) Event {
	t.Helper()
	e, err := s.Act(context.Background(), token, a)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func wantErrorCode(t *testing.T, err error, code string) {
	t.Helper()
	var input *InputError
	if !errors.As(err, &input) || input.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

func TestEncounterSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "world.db")
	s := openWorld(t, path)

	a := join(t, s, alder)
	b := join(t, s, birch)
	returning, err := s.Join(ctx, alder, a.Name)
	if err != nil {
		t.Fatal(err)
	}
	if a.LocationID == b.LocationID || a.ID != returning.ID {
		t.Fatal("join must give distinct birthplaces and retain a returning identity")
	}
	start := observe(t, s, alder, 0)
	if len(start.Inventory) != 0 || len(start.Items) == 0 || len(start.Nearby) != 0 {
		t.Fatalf("unexpected birth state: %+v", start)
	}

	firstSpeech := act(t, s, alder, Action{RequestID: "calling-out", Type: "say", Text: "有人吗？"})
	distant := observe(t, s, birch, 0)
	if len(distant.Heard) != 0 {
		t.Fatalf("heard a distant event %d", firstSpeech.ID)
	}

	take := Action{RequestID: "take-one", Type: "take", Target: start.Items[0].ID}
	taken := act(t, s, alder, take)
	if retried := act(t, s, alder, take); retried.ID != taken.ID {
		t.Fatal("retry created a second action")
	}
	_, err = s.Act(ctx, alder, Action{RequestID: take.RequestID, Type: "say", Text: "与第一次不同"})
	wantErrorCode(t, err, "conflict")
	act(t, s, alder, Action{RequestID: "walk-over", Type: "move", Target: b.LocationID})
	said := act(t, s, alder, Action{RequestID: "speak-nearby", Type: "say", Text: "上游的水浅一些。"})
	act(t, s, birch, Action{RequestID: "head-upstream", Type: "move", Target: a.LocationID})

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openWorld(t, path)
	defer s.Close()
	remembered := observe(t, s, birch, distant.Cursor)
	if len(remembered.Heard) != 1 || remembered.Heard[0].ID != said.ID || remembered.Heard[0].Text != said.Text {
		t.Fatalf("nearby speech must survive separation and restart: %+v", remembered.Heard)
	}
	if all := observe(t, s, birch, 0); len(all.Heard) != 1 || all.Heard[0].ID != said.ID {
		t.Fatal("moving to another bank changed the history of what was heard")
	}
	if next := observe(t, s, birch, remembered.Cursor); len(next.Heard) != 0 {
		t.Fatal("delivered speech repeated after cursor")
	}
	resumed := observe(t, s, alder, 0)
	if resumed.Self.LocationID != b.LocationID || len(resumed.Inventory) != 1 || resumed.Inventory[0].ID != take.Target {
		t.Fatalf("lost location or item after restart: %+v", resumed)
	}
	if retried := act(t, s, alder, take); retried.ID != taken.ID {
		t.Fatal("lost idempotency record after restart")
	}
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Residents) != 2 || len(snap.Events) != 7 {
		t.Fatalf("expected 2 joins and 5 actions: %+v", snap.Events)
	}
}

func TestOneItemHasOneHolder(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	a := join(t, s, alder)
	join(t, s, birch)
	act(t, s, birch, Action{RequestID: "walk-over", Type: "move", Target: a.LocationID})
	item := observe(t, s, alder, 0).Items[0]
	var group sync.WaitGroup
	group.Add(2)
	start := make(chan struct{})
	tokens := []string{alder, birch}
	var results [2]error
	for i, token := range tokens {
		go func(i int, token string) {
			defer group.Done()
			<-start
			_, results[i] = s.Act(ctx, token, Action{RequestID: "take-once", Type: "take", Target: item.ID})
		}(i, token)
	}
	close(start)
	group.Wait()
	if (results[0] == nil) == (results[1] == nil) {
		t.Fatalf("expected exactly one successful take: %v", results)
	}
	i := 0
	if results[0] != nil {
		i = 1
	}
	wantErrorCode(t, results[1-i], "conflict")
	winner := observe(t, s, tokens[i], 0)
	loser := observe(t, s, tokens[1-i], 0)
	if len(winner.Inventory) != 1 || winner.Inventory[0].ID != item.ID || len(loser.Inventory) != 0 {
		t.Fatal("item ownership was inconsistent")
	}
	_, err := s.Act(ctx, tokens[1-i], Action{RequestID: "drop-other", Type: "drop", Target: item.ID})
	wantErrorCode(t, err, "conflict")
	act(t, s, tokens[i], Action{RequestID: "drop-owned", Type: "drop", Target: item.ID})
	act(t, s, tokens[1-i], Action{RequestID: "second-take", Type: "take", Target: item.ID})
}

func TestPublicEventPages(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	speaker := join(t, s, alder)
	join(t, s, birch)
	act(t, s, birch, Action{RequestID: "meet", Type: "move", Target: speaker.LocationID})
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 103; i++ {
		act(t, s, alder, Action{RequestID: fmt.Sprintf("speech-%d", i), Type: "say", Text: fmt.Sprintf("第%d次", i)})
	}
	heard := observe(t, s, birch, snap.Cursor)
	if !heard.HasMore || heard.Cursor != snap.Cursor+100 || heard.Survival.Cursor != snap.Cursor+103 {
		t.Fatalf("paged speech cursor %d must be independent of current survival revision %d", heard.Cursor, heard.Survival.Cursor)
	}
	cursor := snap.Cursor
	for _, n := range []int{100, 3, 0} {
		p, err := s.Events(ctx, cursor)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Events) != n || p.HasMore != (n == 100) {
			t.Fatalf("cursor %d: got %d events and has_more=%v", cursor, len(p.Events), p.HasMore)
		}
		for _, e := range p.Events {
			if e.ID != cursor+1 {
				t.Fatalf("missing or repeated event after %d: %+v", cursor, e)
			}
			cursor = e.ID
		}
		if p.Cursor != cursor {
			t.Fatalf("expected cursor %d, got %d", cursor, p.Cursor)
		}
	}
}
