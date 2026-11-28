package world

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPairedDeviceCanResumeManualLifeChoice(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "river.db"))
	defer s.Close()
	join(t, s, alder)
	token := strings.Repeat("f", 64)
	pair, err := s.IssuePetPairing(ctx, alder)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.PairPet(ctx, token, pair.Code); err != nil {
		t.Fatal(err)
	}
	event, err := s.PetLifeAction(ctx, token, Action{RequestID: "wood", Type: "gather", Target: "wood"})
	if err != nil || event.Type != "gather" {
		t.Fatal(event, err)
	}
	if _, err = s.PetLifeAction(ctx, token, Action{RequestID: "fiber", Type: "gather", Target: "fiber"}); err != nil {
		t.Fatal(err)
	}
	state, err := s.PetState(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	makePiece := Action{RequestID: "raft", Type: "work_make", Target: "lash", Text: "芦苇舟"}
	if !slices.ContainsFunc(state.Observation.Life.Choices, func(c LifeChoice) bool {
		return c.Type == makePiece.Type && c.Target == makePiece.Target
	}) {
		t.Fatal("craft not discoverable from pet state")
	}
	created, err := s.PetLifeAction(ctx, token, makePiece)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CommandPet(ctx, token, PetCommand{Kind: "roam", RequestID: "wander"}); err != nil {
		t.Fatal(err)
	}
	// The commit may have succeeded before a dropped response; a second
	// device is allowed to start roaming before the first one reconnects.
	again, err := s.PetLifeAction(ctx, token, makePiece)
	if err != nil || again != created {
		t.Fatalf("retry after handoff: %+v, %v", again, err)
	}
	makePiece.RequestID = "second-raft"
	_, err = s.PetLifeAction(ctx, token, makePiece)
	wantErrorCode(t, err, "conflict")
	public, err := s.PublicLife(ctx)
	if err != nil || len(public.Choices) != 0 {
		t.Fatalf("public view contained personal prompts: %v, %v", public.Choices, err)
	}
	if err = s.UnpairPet(ctx, token); err != nil {
		t.Fatal(err)
	}
	_, err = s.PetLifeAction(ctx, token, makePiece)
	wantErrorCode(t, err, "unauthorized")
}
