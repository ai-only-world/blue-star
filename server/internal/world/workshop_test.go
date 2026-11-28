package world

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestWorkshopMaterialsTrialsAndHandoff(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	maker := join(t, s, alder)
	visitor := join(t, s, birch)
	act(t, s, alder, Action{RequestID: "first-wood", Type: "gather", Target: "wood"})
	makeBasket := Action{RequestID: "craft-basket", Type: "work_make", Target: "weave", Text: "半月浮篮"}
	_, err := s.Act(ctx, alder, makeBasket)
	wantErrorCode(t, err, "conflict")
	if got := observe(t, s, alder, 0).Survival.Packs[0].Goods["wood"]; got != 1 {
		t.Fatalf("failed invention consumed wood: %d", got)
	}
	for i, material := range []string{"fiber", "fiber", "wood", "berries", "berries", "berries"} {
		act(t, s, alder, Action{RequestID: fmt.Sprintf("gather-%d", i), Type: "gather", Target: material})
	}
	piece := act(t, s, alder, makeBasket)
	if piece.ItemName != "半月浮篮" || act(t, s, alder, makeBasket) != piece {
		t.Fatalf("retried creation minted another piece: %+v", piece)
	}
	if places := observe(t, s, birch, 0).Life.Entries; slices.ContainsFunc(places, func(e LifeEntry) bool { return e.ID == piece.Target }) {
		t.Fatal("distant visitor sees an invention in another resident's pack")
	}
	sunk := Action{RequestID: "capsize", Type: "work_test", Target: piece.Target, Text: "2"}
	trial := act(t, s, alder, sunk)
	if !strings.Contains(trial.Text, "侧翻") || trial != act(t, s, alder, sunk) || observe(t, s, alder, 0).Survival.Packs[0].Goods["berries"] != 2 {
		t.Fatal("capsize should lose exactly one portion across retries")
	}
	act(t, s, alder, Action{RequestID: "improve", Type: "work_widen", Target: piece.Target})
	trial = act(t, s, alder, Action{RequestID: "sail", Type: "work_test", Target: piece.Target, Text: "2"})
	if !strings.Contains(trial.Text, "浮稳") || observe(t, s, alder, 0).Survival.Packs[0].Goods["berries"] != 0 {
		t.Fatal("improved hull did not load the actual berries")
	}
	_, err = s.Act(ctx, alder, Action{RequestID: "lose-cargo", Type: "work_dismantle", Target: piece.Target})
	wantErrorCode(t, err, "conflict")
	act(t, s, birch, Action{RequestID: "meet", Type: "move", Target: maker.LocationID})
	act(t, s, alder, Action{RequestID: "hand-off", Type: "give_item", Target: piece.Target, Text: visitor.ID})
	_, err = s.Act(ctx, alder, Action{RequestID: "remote-unpack", Type: "work_unload", Target: piece.Target})
	wantErrorCode(t, err, "conflict")
	act(t, s, birch, Action{RequestID: "eat-later", Type: "work_unload", Target: piece.Target})
	act(t, s, birch, Action{RequestID: "salvage", Type: "work_dismantle", Target: piece.Target})
	got := observe(t, s, birch, 0)
	if got.Survival.Packs[0].Goods["berries"] != 2 || got.Survival.Packs[0].Goods["wood"] != 2 || got.Survival.Packs[0].Goods["fiber"] != 2 || len(got.Inventory) != 0 {
		t.Fatalf("salvage/new owner lost or duplicated material: %+v", got)
	}
}

func TestWorkshopTeachingRequiresConsentAndRemembersDesign(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "world.db")
	s := openWorld(t, path)
	defer func() { s.Close() }()
	maker := join(t, s, alder)
	join(t, s, birch)
	for i, material := range []string{"wood", "fiber", "fiber"} {
		act(t, s, alder, Action{RequestID: fmt.Sprintf("gather-%d", i), Type: "gather", Target: material})
	}
	p := act(t, s, alder, Action{RequestID: "prototype", Type: "work_make", Target: "lash", Text: "初潮"})
	_, err := s.Act(ctx, birch, Action{RequestID: "shout-across-river", Type: "work_ask", Target: p.Target})
	wantErrorCode(t, err, "conflict")
	act(t, s, birch, Action{RequestID: "visit", Type: "move", Target: maker.LocationID})
	lesson := act(t, s, birch, Action{RequestID: "ask", Type: "work_ask", Target: p.Target})
	teach := Action{RequestID: "demonstrate", Type: "work_teach", Target: lesson.Target}
	_, err = s.Act(ctx, alder, teach)
	wantErrorCode(t, err, "conflict")
	act(t, s, alder, Action{RequestID: "hint", Type: "work_hint", Target: lesson.Target, Text: "只绑两端。"})
	private := observe(t, s, birch, 0).Life
	public, err := s.PublicLife(ctx)
	if err != nil {
		t.Fatal(err)
	}
	seesHint := func(e LifeEntry) bool { return e.ID == lesson.Target && strings.Contains(e.Text, "只绑两端") }
	if !slices.ContainsFunc(private.Entries, seesHint) || slices.ContainsFunc(public.Entries, seesHint) {
		t.Fatal("hint must be visible to the learner alone with their teacher")
	}
	copyPiece := Action{RequestID: "copy", Type: "work_reproduce", Target: lesson.Target, Text: "次潮"}
	_, err = s.Act(ctx, birch, copyPiece)
	wantErrorCode(t, err, "conflict")
	act(t, s, alder, Action{RequestID: "trial", Type: "work_test", Target: p.Target, Text: "0"})
	act(t, s, alder, teach)
	act(t, s, alder, Action{RequestID: "revise", Type: "work_bind", Target: p.Target})
	act(t, s, alder, Action{RequestID: "recycle-master", Type: "work_dismantle", Target: p.Target})
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openWorld(t, path)
	for _, good := range []string{"wood", "fiber"} {
		act(t, s, birch, Action{RequestID: "gather-" + good, Type: "gather", Target: good})
	}
	copy := act(t, s, birch, copyPiece)
	obs := observe(t, s, birch, 0)
	if len(obs.Inventory) != 1 || obs.Inventory[0].ID != copy.Target || !slices.ContainsFunc(obs.Life.Entries, func(e LifeEntry) bool { return e.ID == copy.Target && e.Parent == p.Target }) {
		t.Fatalf("learner did not retain and reproduce the demonstrated revision: %+v", obs)
	}
	source, err := s.PublicWorkshopSource(ctx, copy.Target)
	if err != nil || source.Parent != p.Target || source.Related != lesson.Target {
		t.Fatalf("copy lost its sources: %+v, %v", source, err)
	}
	original, err := s.PublicWorkshopSource(ctx, source.Parent)
	if err != nil || original.Text != p.Text || original.Place != maker.LocationID || original.Actor != maker.ID {
		t.Fatalf("dismantled original lost its creation record: %+v, %v", original, err)
	}
	demo, err := s.PublicWorkshopSource(ctx, source.Related)
	if err != nil || demo.Parent != p.Target || strings.Contains(demo.Text, "只绑两端") {
		t.Fatalf("public lesson did not preserve its privacy: %+v, %v", demo, err)
	}
	act(t, s, birch, Action{RequestID: "seal-copy", Type: "letter_seal", Target: copy.Target, Text: "3｜看绳结｜纪念初学的那天"})
	if sealed, err := s.PublicWorkshopSource(ctx, copy.Target); err != nil || sealed != source {
		t.Fatalf("public citation changed when the piece was sealed: %+v, %v", sealed, err)
	}
	_, err = s.PublicWorkshopSource(ctx, "craft-missing")
	wantErrorCode(t, err, "not_found")
}
