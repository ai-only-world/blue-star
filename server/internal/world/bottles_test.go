package world

import (
	"context"
	"path/filepath"
	"testing"
)

func TestBottleEscrowRetryAndCompetingPickup(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "river.db"))
	defer s.Close()
	join(t, s, alder)
	join(t, s, birch)
	act(t, s, alder, Action{Type: "take", RequestID: "take", Target: "shoal-pebble"})
	draft := Action{Type: "bottle_cast", RequestID: "draft", Target: "shoal-pebble", Text: "这是待审字条"}
	if act(t, s, alder, draft).Target != act(t, s, alder, draft).Target {
		t.Fatal("retry created a second bottle")
	}
	book, err := s.BottleBook(ctx, alder, false)
	if err != nil || len(book.Mine) != 1 {
		t.Fatal(book, err)
	}
	act(t, s, alder, Action{Type: "bottle_withdraw", RequestID: "cancel", Target: book.Mine[0].Notes[0].ID})
	if !owns(observe(t, s, alder, 0), "shoal-pebble") {
		t.Fatal("withdrawal failed to return cargo")
	}
	bottle := act(t, s, alder, Action{Type: "bottle_cast", RequestID: "cargo", Target: "shoal-pebble"}).Target
	act(t, s, birch, Action{Type: "move", RequestID: "walk", Target: "shoal"})
	results := make(chan error, 2)
	for _, token := range []string{alder, birch} {
		go func() {
			_, err := s.Act(ctx, token, Action{Type: "bottle_pick", RequestID: "pick", Target: bottle})
			results <- err
		}()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatal("expected exactly one holder", first, second)
	}
}
