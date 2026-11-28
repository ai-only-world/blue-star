package world

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func timelineCursor(t *testing.T, s *Store, token string) *int64 {
	t.Helper()
	o := observe(t, s, token, 0)
	return &o.Survival.Cursor
}

func TestTimelineSameCheckpointIndependentResidentsAndArchive(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2031, 2, 1, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(t.TempDir(), "blue.db")
	open := func() *Store {
		s, err := openWorldClock(path, 10, func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	alice := join(t, s, alder)
	bob := join(t, s, birch)
	other := strings.Repeat("c", 64)
	join(t, s, other)
	act(t, s, alder, Action{RequestID: "before-fork", Type: "take", Target: "shoal-pebble"})
	initial := observe(t, s, alder, 0)
	experiment, err := s.CreateTimeline(ctx, alder, "first")
	if err != nil {
		t.Fatal(err)
	}
	id := experiment.ID
	duplicate, err := s.CreateTimeline(ctx, alder, "first")
	if err != nil || duplicate.ID != id {
		t.Fatalf("create retry: %v %v", duplicate, err)
	}
	_, err = s.StartTimeline(ctx, birch, id)
	wantErrorCode(t, err, "forbidden")
	_, err = s.StartTimeline(ctx, alder, id)
	wantErrorCode(t, err, "conflict")
	a, err := s.ConsentTimeline(ctx, alder, id, "seed-a", &initial.Cursor)
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.ConsentTimeline(ctx, birch, id, "seed-b", timelineCursor(t, s, birch))
	if err != nil {
		t.Fatal(err)
	}
	act(t, s, birch, Action{RequestID: "not-ready", Type: "say", Text: "等我准备好。"})
	_, err = s.StartTimeline(ctx, alder, id)
	wantErrorCode(t, err, "conflict")
	if _, err = s.ConsentTimeline(ctx, birch, id, "seed-b", &initial.Cursor); err == nil {
		t.Fatal("stale observed cursor accepted")
	}
	if _, err = s.ConsentTimeline(ctx, birch, id, "seed-b", timelineCursor(t, s, birch)); err != nil {
		t.Fatal(err)
	}
	timeline, err := s.StartTimeline(ctx, alder, id)
	if err != nil {
		t.Fatal(err)
	}
	if timeline.State != "running" || timeline.EndDay-timeline.StartDay != 7 || len(timeline.Participants) != 2 || timeline.Cursor <= initial.Cursor {
		t.Fatalf("bad checkpoint %v", timeline)
	}
	t0, err := s.StartTimeline(ctx, alder, id)
	if err != nil || !reflect.DeepEqual(timeline, t0) {
		t.Fatalf("start retry %v %v", t0, err)
	}
	_, err = s.ConsentTimeline(ctx, other, id, "late", nil)
	wantErrorCode(t, err, "forbidden")
	_, err = s.ConsentTimeline(ctx, birch, id, "later-memory", nil)
	wantErrorCode(t, err, "forbidden")
	for _, check := range []struct{ lane, key string }{{"b", a.AToken}, {"a", a.BToken}, {"a", alder}} {
		_, err = s.ObserveTimeline(ctx, id, check.lane, check.key, timeline.Cursor)
		wantErrorCode(t, err, "unauthorized")
	}
	_, err = s.Observe(ctx, a.AToken, 0)
	wantErrorCode(t, err, "unauthorized")
	oa, err := s.ObserveTimeline(ctx, id, "a", a.AToken, 0)
	if err != nil {
		t.Fatal(err)
	}
	ob, err := s.ObserveTimeline(ctx, id, "b", a.BToken, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ob.Bottles) != 1 || len(oa.Bottles) != 0 {
		t.Fatalf("expected perturbation, got %+v %+v", oa.Bottles, ob.Bottles)
	}
	bottle := ob.Bottles[0].ID
	ob.Bottles = oa.Bottles
	if !reflect.DeepEqual(oa, ob) {
		t.Fatalf("checkpoint projections diverged before action: A=%+v B=%+v", oa, ob)
	}
	if !reflect.DeepEqual(oa.Inventory, initial.Inventory) {
		t.Fatalf("lost held item %+v", oa)
	}
	// Exactly one shared start; each lane owns its items, receipts and movement.
	take := Action{RequestID: "shared-turn", Type: "bottle_pick", Target: bottle}
	picked, err := s.ActTimeline(ctx, id, "b", a.BToken, take)
	if err != nil || picked.Type != "bottle_pick" {
		t.Fatalf("pick: %+v %v", picked, err)
	}
	move := Action{RequestID: "shared-turn", Type: "move", Target: bob.LocationID}
	moved, err := s.ActTimeline(ctx, id, "a", a.AToken, move)
	if err != nil || moved.LocationID != bob.LocationID {
		t.Fatalf("move: %+v %v", moved, err)
	}
	if _, err = s.ActTimeline(ctx, id, "a", a.AToken, Action{RequestID: "before-fork", Type: "take", Target: "shoal-pebble"}); err == nil {
		t.Fatal("replayed original action")
	}
	if o := observe(t, s, alder, 0); o.Self.LocationID != alice.LocationID || len(o.Bottles) != 0 {
		t.Fatalf("parent changed: %+v", o)
	}
	first, err := s.CompareTimeline(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if first.A.EventCount != 1 || first.B.EventCount != 1 || first.A.Residents[0].LocationID == first.B.Residents[0].LocationID || len(first.A.Residents) != 2 {
		t.Fatalf("comparison %+v", first)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	defer s.Close()
	if got, err := s.ActTimeline(ctx, id, "a", a.AToken, move); err != nil || got.ID != moved.ID {
		t.Fatalf("retry after restart: %v %v", got, err)
	}
	// Simultaneous local runners keep separate observation cursors.
	if _, err = s.ActTimeline(ctx, id, "a", b.AToken, Action{RequestID: "interview", Type: "say", Text: "看见瓶子了吗？"}); err != nil {
		t.Fatal(err)
	}
	oa, err = s.ObserveTimeline(ctx, id, "a", a.AToken, timeline.Cursor)
	if err != nil || len(oa.Heard) != 1 {
		t.Fatalf("A hearing: %+v %v", oa.Heard, err)
	}
	ob, err = s.ObserveTimeline(ctx, id, "b", a.BToken, timeline.Cursor)
	if err != nil || len(ob.Heard) != 0 {
		t.Fatalf("B hearing: %+v %v", ob.Heard, err)
	}
	now = now.Add(7 * 10 * time.Second)
	frozen, err := s.CompareTimeline(ctx, id)
	if err != nil || frozen.Timeline.State != "finished" {
		t.Fatalf("not frozen: %+v %v", frozen, err)
	}
	_, err = s.ActTimeline(ctx, id, "a", b.AToken, Action{RequestID: "late", Type: "say", Text: "太迟了。"})
	wantErrorCode(t, err, "conflict")
	second, err := s.CreateTimeline(ctx, birch, "next")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConsentTimeline(ctx, birch, second.ID, "new-day", timelineCursor(t, s, birch)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartTimeline(ctx, birch, second.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(path+".timelines", id)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expired files still present: %v", err)
	}
	archived, err := s.CompareTimeline(ctx, id)
	if err != nil || !reflect.DeepEqual(archived.A, frozen.A) || !reflect.DeepEqual(archived.B, frozen.B) {
		t.Fatalf("archive changed comparison: %+v %v", archived, err)
	}
	if got, err := s.ActTimeline(ctx, id, "a", a.AToken, move); err != nil || got.ID != moved.ID {
		t.Fatalf("archived retry: %v %v", got, err)
	}
	if _, err = s.ActTimeline(ctx, id, "a", b.AToken, move); err == nil {
		t.Fatal("another resident recovered a receipt")
	}
	page, err := s.TimelineEvents(ctx, id, "a", moved.ID)
	if err != nil || len(page.Events) != 1 || page.Events[0].ActorID != bob.ID {
		t.Fatalf("archived page: %+v %v", page, err)
	}
}

func TestTimelineConsentWithdrawalAndRotation(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	join(t, s, alder)
	join(t, s, birch)
	t1, err := s.CreateTimeline(ctx, alder, "lab")
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.ConsentTimeline(ctx, birch, t1.ID, "old", timelineCursor(t, s, birch))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.LeaveTimeline(ctx, birch, t1.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.StartTimeline(ctx, alder, t1.ID)
	wantErrorCode(t, err, "conflict")
	fresh, err := s.ConsentTimeline(ctx, birch, t1.ID, "new", timelineCursor(t, s, birch))
	if err != nil {
		t.Fatal(err)
	}
	if old.AToken == fresh.AToken {
		t.Fatal("old key reusable")
	}
	// A pending letter and a desktop instruction do not necessarily emit public
	// events; both still invalidate the local preparation.
	act(t, s, birch, Action{RequestID: "quiet-bottle", Type: "bottle_cast", Text: "仅在此存档中等待审核。"})
	_, err = s.StartTimeline(ctx, alder, t1.ID)
	wantErrorCode(t, err, "conflict")
	if _, err = s.ConsentTimeline(ctx, birch, t1.ID, "after-letter", timelineCursor(t, s, birch)); err != nil {
		t.Fatal(err)
	}
	if err = s.CommandPet(ctx, birch, PetCommand{RequestID: "private-task", Kind: "outing"}); err != nil {
		t.Fatal(err)
	}
	_, err = s.StartTimeline(ctx, alder, t1.ID)
	wantErrorCode(t, err, "conflict")
	fresh, err = s.ConsentTimeline(ctx, birch, t1.ID, "pet-saved", timelineCursor(t, s, birch))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartTimeline(ctx, alder, t1.ID); err != nil {
		t.Fatal(err)
	}
	// A running desktop task remains exclusively in its original world.
	mark := Action{RequestID: "fork-only", Type: "say", Text: "在这里我自己行动。"}
	if _, err = s.ActTimeline(ctx, t1.ID, "a", fresh.AToken, mark); err != nil {
		t.Fatal(err)
	}
	_, err = s.Act(ctx, birch, mark)
	wantErrorCode(t, err, "conflict")
	_, err = s.ObserveTimeline(ctx, t1.ID, "a", old.AToken, 0)
	wantErrorCode(t, err, "unauthorized")
	t2, err := s.CreateTimeline(ctx, alder, "trial-2")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CancelTimeline(ctx, birch, t2.ID)
	wantErrorCode(t, err, "forbidden")
	cancelled, err := s.CancelTimeline(ctx, alder, t2.ID)
	if err != nil || cancelled.State != "cancelled" {
		t.Fatalf("cancelled=%+v err=%v", cancelled, err)
	}
	_, err = s.ConsentTimeline(ctx, birch, t2.ID, "no", nil)
	wantErrorCode(t, err, "conflict")
}
