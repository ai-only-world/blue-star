package world

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFirstEncounterRebuildsSceneAtClipStart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "world.db")
	s := openWorld(t, path)
	a := join(t, s, alder, "桤木")
	b := join(t, s, birch, "白桦")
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
	a := join(t, s, alder, "桤木")
	join(t, s, birch, "白桦")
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
