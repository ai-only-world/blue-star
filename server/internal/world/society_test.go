package world

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestSocialRulesAreWrittenAndActedOnByResidents(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "river.db"))
	defer s.Close()
	a := join(t, s, alder, "桤木")
	b := join(t, s, birch, "白桦")
	visitor := strings.Repeat("c", 64)
	join(t, s, visitor, "石溪")
	n := 0
	do := func(token, kind, target, text string) Event {
		t.Helper()
		n++
		return act(t, s, token, Action{RequestID: fmt.Sprint(n), Type: kind, Target: target, Text: text})
	}
	fails := func(token, kind, target, text string) {
		t.Helper()
		n++
		_, err := s.Act(ctx, token, Action{RequestID: fmt.Sprint(n), Type: kind, Target: target, Text: text})
		wantErrorCode(t, err, "conflict")
	}
	world := func(token string) *Survival { t.Helper(); return observe(t, s, token, 0).Survival }

	fails(alder, "build", "", "")
	if len(world(alder).Camps) != 0 {
		t.Fatal("failed contribution created a camp")
	}
	do(birch, "move", a.LocationID, "")
	for _, token := range []string{alder, birch, alder} {
		do(token, "gather", "wood", "")
		do(token, "build", "", "")
	}
	c := world(birch).Camps[0]
	if !c.Complete || c.Progress != 3 || len(c.Stock) != 0 {
		t.Fatalf("camp=%+v", c)
	}
	fails(alder, "build", "", "")
	tid := do(alder, "found_tribe", "", "浅滩").Target
	if tid == "" {
		t.Fatal("formation event did not record tribe ID")
	}
	rule := "如果今天空手回来，可从共同的篮中拿一份。"
	rid := do(alder, "propose_rule", "", rule).Target

	// Neither a recorded promise nor an unsuccessful hunt moves any goods.
	do(alder, "gather", "berries", "")
	do(alder, "deposit", "berries", "")
	miss := do(birch, "hunt", "", "")
	if !strings.Contains(miss.Text, "空手") {
		t.Fatal(miss)
	}
	before := world(birch)
	if before.Camps[0].Stock["berries"] != 1 || before.Packs[0].Goods["berries"] != 0 {
		t.Fatal("rule or hunt redistributed food")
	}
	// The visitor can decide to eat from the stores before joining the tribe.
	do(birch, "withdraw", "berries", "")
	fails(alder, "withdraw", "berries", "")
	do(birch, "eat", "berries", "")
	do(alder, "gather", "berries", "")
	do(alder, "give", b.ID, "berries")
	if world(birch).Packs[0].Goods["berries"] != 1 {
		t.Fatal("voluntary gift missing")
	}
	do(birch, "join_tribe", tid, "")
	tribe := world(birch).Tribes[0]
	if tribe.Agreements[0].Text != rule || len(tribe.Members) != 2 || len(tribe.Agreements[0].Endorsements) != 0 {
		t.Fatalf("joining should disclose, not endorse, the rule: %+v", tribe)
	}
	do(birch, "endorse_rule", rid, "")
	do(birch, "move", "spring", "")
	travel := world(birch)
	if len(travel.Camps) != 0 || travel.Tribes[0].Agreements[0].Endorsements[0] != b.ID {
		t.Fatal("travelling member lost rule or sees remote stock")
	}
	if remote := world(visitor); len(remote.Camps) != 0 || len(remote.Tribes) != 0 {
		t.Fatal("remote stranger can see the settlement")
	}
	do(birch, "withdraw_rule", rid, "")
	if world(birch).Tribes[0].Agreements[0].Withdrawn {
		t.Fatal("supporter erased someone else's agreement")
	}
	do(birch, "leave_tribe", "", "")
	fails(birch, "endorse_rule", rid, "")
	fails(birch, "join_tribe", tid, "")
	do(alder, "withdraw_rule", rid, "")
	if !world(alder).Tribes[0].Agreements[0].Withdrawn {
		t.Fatal("withdrawn proposal lost its provenance")
	}
	// The world also permits a group with entirely different conventions.
	for range 3 {
		do(birch, "gather", "wood", "")
		do(birch, "build", "", "")
	}
	upstream := do(birch, "found_tribe", "", "上游").Target
	do(birch, "propose_rule", "", "大伙儿先放自己留作明天的份额。")
	snap, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Survival.Tribes) != 2 || upstream == tid || len(world(alder).Tribes) != 1 || len(world(birch).Tribes) != 1 {
		t.Fatal("two communities merged or leaked")
	}
}

func TestCampConcurrentLastRationAndDuplicateCommand(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "river.db"))
	defer s.Close()
	join(t, s, alder, "秋")
	join(t, s, birch, "夏")
	act(t, s, birch, Action{RequestID: "meet", Type: "move", Target: "shoal"})
	for i := range 3 {
		act(t, s, alder, Action{RequestID: fmt.Sprintf("g-%d", i), Type: "gather", Target: "wood"})
		act(t, s, alder, Action{RequestID: fmt.Sprintf("b-%d", i), Type: "build"})
	}
	act(t, s, alder, Action{RequestID: "g", Type: "gather", Target: "berries"})
	cmd := Action{RequestID: "store-it", Type: "deposit", Target: "berries"}
	first := act(t, s, alder, cmd)
	if retry := act(t, s, alder, cmd); retry.ID != first.ID {
		t.Fatal("retried deposit twice")
	}
	results := make(chan error, 2)
	for _, token := range []string{alder, birch} {
		go func() {
			_, err := s.Act(context.Background(), token, Action{RequestID: "last-ration", Type: "withdraw", Target: "berries"})
			results <- err
		}()
	}
	n := 0
	for range 2 {
		if err := <-results; err == nil {
			n++
		} else {
			wantErrorCode(t, err, "conflict")
		}
	}
	if n != 1 {
		t.Fatalf("expected one withdrawal, got %d", n)
	}
	snap, err := s.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	stored := snap.Survival.Camps[0].Stock["berries"]
	total := stored
	for _, pack := range snap.Survival.Packs {
		total += pack.Goods["berries"]
	}
	if stored != 0 || total != 1 {
		t.Fatalf("stock=%d world sum=%d", stored, total)
	}
}
