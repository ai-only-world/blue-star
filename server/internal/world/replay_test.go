package world

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestFirstEncounterRebuildsSceneAtClipStart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "world.db")
	s := openWorld(t, path)
	a := join(t, s, alder)
	b := join(t, s, birch)
	act(t, s, alder, Action{RequestID: "collect", Type: "take", Target: "shoal-branch"})
	act(t, s, alder, Action{RequestID: "upriver", Type: "move", Target: "spring"})
	act(t, s, birch, Action{RequestID: "collect", Type: "take", Target: "bend-twig"})
	act(t, s, birch, Action{RequestID: "set-down", Type: "drop", Target: "bend-twig"})
	checkpoint, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	checkpoint.Events = []Event{}
	checkpoint.Survival = nil // This clip reconstructs positions and items, not historical survival.
	for i := 0; i < 10; i++ {
		act(t, s, alder, Action{RequestID: fmt.Sprintf("alone-%d", i), Type: "say", Text: "只有流水声。"})
	}
	if clip, err := s.FirstEncounter(ctx); err != nil || clip != nil {
		t.Fatalf("solo speech labelled as encounter: %v %v", clip, err)
	}
	act(t, s, alder, Action{RequestID: "travel", Type: "move", Target: "shoal"})
	act(t, s, birch, Action{RequestID: "travel", Type: "move", Target: "shoal"})
	heard := act(t, s, alder, Action{RequestID: "hello", Type: "say", Text: "你好。"})
	act(t, s, alder, Action{RequestID: "set-down", Type: "drop", Target: "shoal-branch"})
	for i := 0; i < 20; i++ {
		act(t, s, birch, Action{RequestID: fmt.Sprintf("answer-%d", i), Type: "say", Text: "听到了。"})
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openWorld(t, path)
	defer s.Close()
	clip, err := s.FirstEncounter(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if clip == nil {
		t.Fatal("missing real encounter")
	}
	if clip.EncounterEventID != heard.ID || clip.LocationID != "shoal" || !reflect.DeepEqual(clip.ResidentIDs, []string{a.ID, b.ID}) {
		t.Fatalf("wrong encounter: %+v", clip)
	}
	if !reflect.DeepEqual(clip.Initial, checkpoint) {
		t.Fatalf("inaccurate historic checkpoint: got %+v want %+v", clip.Initial, checkpoint)
	}
	if len(clip.Events) != 29 || clip.Events[12] != heard || clip.Events[13].Type != "drop" {
		t.Fatalf("wrong clip window: %+v", clip.Events)
	}
	for i, e := range clip.Events {
		if e.ID != clip.Initial.Cursor+int64(i)+1 {
			t.Fatalf("out-of-order event %d", e.ID)
		}
	}
}

func TestFirstEncounterAtGenesis(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	initial, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if initial.Items == nil || initial.Events == nil || initial.Residents == nil {
		t.Fatal("empty arrays should serialize as []")
	}
	a := join(t, s, alder)
	join(t, s, birch)
	act(t, s, birch, Action{RequestID: "meet", Type: "move", Target: a.LocationID})
	act(t, s, birch, Action{RequestID: "hello", Type: "say", Text: "你好"})
	clip, err := s.FirstEncounter(ctx)
	if err != nil || clip == nil {
		t.Fatalf("missing genesis clip: %v", err)
	}
	initial.Survival = nil
	if !reflect.DeepEqual(clip.Initial, initial) {
		t.Fatalf("wrong genesis state: got %+v want %+v", clip.Initial, initial)
	}
}

func TestReplayKeepsSealedTransfersAndCraftedObjectsInTheirHistoricalScene(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s, err := openWorldClock(filepath.Join(t.TempDir(), "world.db"), 60, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	host, guest := join(t, s, alder), join(t, s, birch)
	customer := strings.Repeat("c", 64)
	join(t, s, customer)

	// Save the public inventory immediately after each action. Reconstruct all
	// frames only at the end, after some of the objects have ceased to exist.
	seen := map[int64][]SceneItem{}
	do := func(token, kind, target, words string) Event {
		t.Helper()
		e := act(t, s, token, Action{RequestID: fmt.Sprintf("frame-%d", len(seen)), Type: kind, Target: target, Text: words})
		snapshot, err := s.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		seen[snapshot.Cursor] = snapshot.Items
		return e
	}
	do(birch, "take", "bend-twig", "")
	do(birch, "move", "shoal", "")
	do(alder, "gather", "wood", "")
	do(alder, "gather", "fiber", "")
	raft := do(alder, "work_make", "lash", "渡筏").Target
	do(alder, "work_test", raft, "0")
	lesson := do(birch, "work_ask", raft, "").Target
	do(alder, "work_teach", lesson, "")
	do(birch, "gather", "wood", "")
	do(birch, "gather", "fiber", "")
	do(birch, "work_reproduce", lesson, "副筏")
	bottle := do(alder, "bottle_cast", raft, "").Target
	do(birch, "bottle_pick", bottle, "")
	do(birch, "bottle_swap", bottle, "bend-twig")
	do(birch, "work_dismantle", raft, "")

	do(customer, "take", "reeds-stalk", "")
	do(customer, "move", "bend", "")
	do(customer, "move", "shoal", "")
	shop := do(alder, "shop_invite", guest.ID, "竹苇食摊").Target
	do(birch, "shop_accept", shop, "")
	do(alder, "gather", "berries", "")
	do(alder, "shop_stock", shop, "berries")
	order := do(customer, "shop_order", shop, "berries reeds-stalk").Target
	do(birch, "shop_serve", order, "")

	do(alder, "take", "shoal-branch", "")
	do(alder, "take", "shoal-pebble", "")
	gift := do(alder, "gift_prepare", guest.ID, "秘密贺词").Target
	first := do(alder, "gift_add", gift, "shoal-pebble|秘密来历")
	second := do(alder, "gift_add", gift, "shoal-branch")
	do(alder, "gift_wrap", gift, "")
	hello := do(alder, "say", "", "你好。")
	opened := do(birch, "gift_open", gift, "")
	riddle := do(birch, "riddle_hide", "shoal-pebble", "河谜|秘密答案")
	do(birch, "move", "bend", "")
	do(birch, "riddle_mark", riddle.Target, "去浅滩")
	do(birch, "riddle_publish", riddle.Target, "")
	do(alder, "move", "bend", "")
	do(alder, "riddle_read", riddle.Target, "")
	do(alder, "move", host.LocationID, "")
	solved := do(alder, "riddle_solve", riddle.Target, "秘密答案")
	letter := do(alder, "letter_seal", "shoal-pebble", "1|给后来的河客|秘密本意")
	now = now.Add(time.Minute)
	do(birch, "move", host.LocationID, "")
	read := do(birch, "letter_interpret", letter.Target, "有纪念意义")

	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for cursor, want := range seen {
		frame, err := s.itemsAt(ctx, tx, cursor)
		if err != nil || !reflect.DeepEqual(frame, want) {
			t.Fatalf("history at %d: got %+v (%v), want %+v", cursor, frame, err, want)
		}
	}
	clip, err := s.FirstEncounter(ctx)
	if err != nil || clip == nil || clip.EncounterEventID != hello.ID {
		t.Fatalf("first encounter: %+v, %v", clip, err)
	}
	if !reflect.DeepEqual(clip.Initial.Items, seen[clip.Initial.Cursor]) {
		t.Fatalf("wrong inventory immediately before replay: %+v", clip.Initial.Items)
	}
	for _, e := range []Event{first, second, opened, riddle, solved, letter, read} {
		if !reflect.DeepEqual(clip.ItemFrames[e.ID], seen[e.ID]) {
			t.Fatalf("missing or inaccurate scene after %s: %+v", e.Type, clip.ItemFrames[e.ID])
		}
	}
	public, err := json.Marshal(clip)
	if err != nil || strings.Contains(string(public), "秘密") {
		t.Fatal("replay exposed a secret input", err)
	}
}
