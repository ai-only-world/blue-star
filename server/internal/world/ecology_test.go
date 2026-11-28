package world

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestForageRegrowsByWorldHourAndCannotBeOverspent(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1800000000, 0)
	s, err := openWorldClock(filepath.Join(t.TempDir(), "world.db"), 24, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	join(t, s, alder, "采集者")
	start := observe(t, s, alder, 0).Survival
	capacity := start.Sites[0].Resources["berries"]
	for i := 0; i < capacity; i++ {
		act(t, s, alder, Action{Type: "gather", Target: "berries", RequestID: fmt.Sprintf("forage-%d", i)})
	}
	empty := observe(t, s, alder, 0).Survival
	_, err = s.Act(ctx, alder, Action{Type: "gather", Target: "berries", RequestID: "one-too-many"})
	wantErrorCode(t, err, "conflict")
	if failed := observe(t, s, alder, 0).Survival; failed.Bodies[0] != empty.Bodies[0] || failed.Packs[0].Goods["berries"] != capacity || failed.Sites[0].Resources["berries"] != 0 {
		t.Fatal("failed harvest charged effort or minted food")
	}
	now = now.Add(3 * time.Second)
	if observe(t, s, alder, 0).Survival.Sites[0].Resources["berries"] != 0 {
		t.Fatal("resource regenerated too early")
	}
	now = now.Add(time.Second)
	atFour := observe(t, s, alder, 0).Survival
	if atFour.Sites[0].Resources["berries"] != 1 || atFour.Bodies[0].Hunger != empty.Bodies[0].Hunger+8 {
		t.Fatalf("at hour 4: %+v", atFour)
	}
	if again := observe(t, s, alder, 0).Survival; again.Sites[0].Resources["berries"] != 1 || again.Bodies[0] != atFour.Bodies[0] {
		t.Fatal("reads advanced survival")
	}
	act(t, s, alder, Action{Type: "gather", Target: "berries", RequestID: "regrown"})
	now = now.Add(time.Hour)
	offline := observe(t, s, alder, 0).Survival
	if offline.Bodies[0].Hunger != 100 || offline.Bodies[0].Thirst != 100 || offline.Bodies[0].Energy != 0 || offline.Sites[0].Resources["berries"] != capacity {
		t.Fatal("world failed to saturate after long absence")
	}
	_, err = s.Act(ctx, alder, Action{Type: "hunt", RequestID: "too-weak"})
	wantErrorCode(t, err, "conflict")
	act(t, s, alder, Action{Type: "rest", RequestID: "regain-energy"})
	act(t, s, alder, Action{Type: "drink", RequestID: "fresh-water"})
	act(t, s, alder, Action{Type: "eat", Target: "berries", RequestID: "meal"})
	act(t, s, alder, Action{Type: "gather", Target: "berries", RequestID: "back-on-feet"})
}

func TestCraftingSharingAndHuntingConserveWorldResources(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	a := join(t, s, alder, "采集者")
	b := join(t, s, birch, "猎人")
	takePart := func(id, good string) { act(t, s, alder, Action{Type: "gather", Target: good, RequestID: id}) }
	takePart("wood", "wood")
	_, err := s.Act(context.Background(), alder, Action{Type: "craft", Target: "basket", RequestID: "missing-fiber"})
	wantErrorCode(t, err, "conflict")
	pack := observe(t, s, alder, 0).Survival.Packs[0]
	if pack.Goods["wood"] != 1 {
		t.Fatal("failed recipe lost its first ingredient")
	}
	takePart("fiber1", "fiber")
	takePart("fiber2", "fiber")
	act(t, s, alder, Action{Type: "craft", Target: "basket", RequestID: "make"})
	takePart("using-basket", "berries")
	obs := observe(t, s, alder, 0).Survival
	if len(obs.Sites) != 1 || len(obs.Bodies) != 1 || len(obs.Packs) != 1 || len(obs.Packs[0].Goods) != 2 || obs.Packs[0].Goods["berries"] != 2 || obs.Packs[0].Goods["basket"] != 1 {
		t.Fatalf("unexpected nearby view or pack %+v", obs)
	}
	share := Action{Type: "give", Target: b.ID, Text: "berries", RequestID: "offer"}
	_, err = s.Act(context.Background(), alder, share)
	wantErrorCode(t, err, "conflict")
	act(t, s, birch, Action{Type: "move", Target: a.LocationID, RequestID: "visit"})
	offered := act(t, s, alder, share)
	if retried := act(t, s, alder, share); retried.ID != offered.ID {
		t.Fatal("duplicate transfer")
	}
	if observe(t, s, alder, 0).Survival.Packs[0].Goods["berries"] != 1 || observe(t, s, birch, 0).Survival.Packs[0].Goods["berries"] != 1 {
		t.Fatal("transfer did not conserve berries")
	}
	hunter := observe(t, s, birch, 0).Survival
	prey := hunter.Sites[0].Resources["prey"]
	empty := act(t, s, birch, Action{Type: "hunt", RequestID: "track1"})
	after := observe(t, s, birch, 0).Survival
	if !strings.Contains(empty.Text, "空手") || after.Sites[0].Resources["prey"] != prey || after.Bodies[0].Energy >= hunter.Bodies[0].Energy {
		t.Fatal("unsuccessful hunt did not cost energy")
	}
	act(t, s, birch, Action{Type: "hunt", RequestID: "track2"})
	fed := observe(t, s, birch, 0).Survival
	if fed.Sites[0].Resources["prey"] != prey-1 || fed.Packs[0].Goods["meat"] != 2 {
		t.Fatal("successful hunt minted or lost prey")
	}
	public, err := s.ReadSurvival(context.Background(), nil, nil)
	if err != nil || len(public.Sites) != 5 || len(public.Packs) != 2 || len(public.Bodies) != 2 {
		t.Fatalf("incomplete public ecology: %v %v", public, err)
	}
}
