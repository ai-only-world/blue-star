package world

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDevicePairingExpiryScopeAndRetry(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s, err := openWorldClock(filepath.Join(t.TempDir(), "world"), 900, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	owner := join(t, s, alder)
	device, second := strings.Repeat("c", 64), strings.Repeat("d", 64)
	ticket, err := s.IssuePetPairing(ctx, alder)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(5 * time.Minute)
	_, err = s.PairPet(ctx, device, ticket.Code)
	wantErrorCode(t, err, "conflict")
	ticket, err = s.IssuePetPairing(ctx, alder)
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		got, err := s.PairPet(ctx, device, ticket.Code)
		if err != nil || got != owner {
			t.Fatalf("retry: %+v %v", got, err)
		}
	}
	_, err = s.PairPet(ctx, second, ticket.Code)
	wantErrorCode(t, err, "conflict")
	_, err = s.Observe(ctx, device, 0)
	wantErrorCode(t, err, "unauthorized")
	_, err = s.Join(ctx, device, "另一身份")
	wantErrorCode(t, err, "forbidden")
	if err = s.UnpairPet(ctx, device); err != nil {
		t.Fatal(err)
	}
	_, err = s.PetState(ctx, device)
	wantErrorCode(t, err, "unauthorized")
	if got, err := s.PetState(ctx, alder); err != nil || got.Observation.Self != owner {
		t.Fatal("lost resident", err)
	}
}

func TestPetHandoffAtomicActionAndManualReplay(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s, err := openWorldClock(filepath.Join(t.TempDir(), "world"), 900, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	join(t, s, alder)
	first, second := strings.Repeat("c", 64), strings.Repeat("d", 64)
	for _, device := range []string{first, second} {
		code, err := s.IssuePetPairing(ctx, alder)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = s.PairPet(ctx, device, code.Code); err != nil {
			t.Fatal(err)
		}
	}
	read := func(token string) PetState {
		t.Helper()
		state, err := s.PetState(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	act(t, s, alder, Action{Type: "gather", Target: "berries", RequestID: "supply"})
	cmd := PetCommand{RequestID: "snack", Kind: "feed", Target: "berries"}
	var wg sync.WaitGroup
	for _, device := range []string{first, second} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.CommandPet(ctx, device, cmd); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	state := read(first)
	if state.Observation.Survival.Packs[0].Goods["berries"] != 0 || state.Journal[len(state.Journal)-1].Kind != "eat" {
		t.Fatal("feed journal or stock", state)
	}
	cmd.Kind = "roam"
	wantErrorCode(t, s.CommandPet(ctx, alder, cmd), "conflict")
	start := PetCommand{Kind: "outing", RequestID: "outing"}
	if err = s.CommandPet(ctx, alder, start); err != nil {
		t.Fatal(err)
	}
	if err = s.ClaimPet(ctx, first); err != nil {
		t.Fatal(err)
	}
	wantErrorCode(t, s.ClaimPet(ctx, second), "conflict")
	_, err = s.Act(ctx, alder, Action{Type: "rest", RequestID: "legacy-runner"})
	wantErrorCode(t, err, "conflict")
	state = read(first)
	turn := PetTurn{Revision: state.Revision, Cursor: state.Observation.Cursor, Action: &Action{Type: "move", Target: "spring"}}
	now = now.Add(19 * time.Second)
	if err = s.ClaimPet(ctx, second); err != nil {
		t.Fatal(err)
	}
	wantErrorCode(t, s.StepPet(ctx, first, turn), "conflict")
	if err = s.StepPet(ctx, second, turn); err != nil {
		t.Fatal(err)
	}
	wantErrorCode(t, s.StepPet(ctx, second, turn), "conflict")
	now = now.Add(6 * time.Second)
	state = read(second)
	bad := PetTurn{Revision: state.Revision, Cursor: state.Observation.Cursor, Action: &Action{Type: "take", Target: "missing"}}
	wantErrorCode(t, s.StepPet(ctx, second, bad), "conflict")
	after := read(second)
	if after.Revision != state.Revision || len(after.Journal) != len(state.Journal) {
		t.Fatal("failed action advanced checkpoint")
	}
	if err = s.CommandPet(ctx, first, PetCommand{Kind: "stay", RequestID: "home"}); err != nil {
		t.Fatal(err)
	}
	if err = s.CommandPet(ctx, second, start); err != nil {
		t.Fatal(err)
	} // replay of an old command after cancellation
	if state = read(first); state.Task != nil || state.Runner != "free" || state.Observation.Location.ID != "spring" {
		t.Fatal("lost checkpoint", state)
	}
}

func TestGiftedKeepsakeHistoryAndShelf(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "world"))
	defer s.Close()
	a, b := join(t, s, alder), join(t, s, birch)
	act(t, s, alder, Action{RequestID: "take", Type: "take", Target: "shoal-pebble"})
	if err := s.CommandPet(ctx, alder, PetCommand{Kind: "display", Target: "shoal-pebble", RequestID: "shelf"}); err != nil {
		t.Fatal(err)
	}
	act(t, s, birch, Action{RequestID: "visit", Type: "move", Target: "shoal"})
	gift := Action{RequestID: "gift", Type: "give_item", Target: "shoal-pebble", Text: b.ID}
	e := act(t, s, alder, gift)
	if replay := act(t, s, alder, gift); replay != e || e.RecipientID != b.ID {
		t.Fatal("gift receipt", replay, e)
	}
	recv, err := s.PetState(ctx, birch)
	if err != nil || recv.Keepsakes["shoal-pebble"].EventID != e.ID || len(recv.Journal) != 1 || recv.Contacts[a.ID].Name != a.Name {
		t.Fatal("recipient memory", recv, err)
	}
	sender, err := s.PetState(ctx, alder)
	if err != nil || sender.Display != "" {
		t.Fatal("gift still on shelf", sender, err)
	}
	// Replays and the live observation must agree on the unique object's owner.
	tx, err := s.reader.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for _, frame := range []struct {
		cursor int64
		owner  string
	}{{e.ID - 1, a.ID}, {e.ID, b.ID}} {
		items, err := s.itemsAt(ctx, tx, frame.cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			if item.ID == gift.Target && item.OwnerID != frame.owner {
				t.Fatalf("wrong historical owner: %+v", item)
			}
		}
	}
}
