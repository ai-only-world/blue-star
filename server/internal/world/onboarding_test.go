package world

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func TestCompetingResidentNames(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	ctx := context.Background()
	offered := make(map[string]string)
	var first, second, name string
	// All starting offers draw from 16 x 16 names.
	for n := 0; n < 257 && name == ""; n++ {
		token := fmt.Sprintf("%064x", n)
		state, err := s.Onboard(ctx, token)
		if err != nil || state.Resident != nil || len(state.Names) != 3 {
			t.Fatalf("unexpected first visit: %+v %v", state, err)
		}
		for _, candidate := range state.Names {
			if earlier, ok := offered[candidate]; ok {
				first, second, name = earlier, token, candidate
				break
			}
			offered[candidate] = token
		}
	}
	if name == "" {
		t.Fatal("expected overlapping offers")
	}
	_, err := s.Join(ctx, first, "系统公告")
	wantErrorCode(t, err, "conflict")
	start := make(chan struct{})
	type result struct {
		token string
		r     Resident
		err   error
	}
	results := make(chan result, 2)
	for _, token := range []string{first, second} {
		go func() {
			<-start
			r, err := s.Join(ctx, token, name)
			results <- result{token, r, err}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil {
		t.Fatal(winner.err)
	}
	wantErrorCode(t, loser.err, "conflict")
	fresh, err := s.Onboard(ctx, loser.token)
	if err != nil || len(fresh.Names) != 3 || slices.Contains(fresh.Names, name) {
		t.Fatalf("stale replacement offers: %+v %v", fresh, err)
	}
	again, err := s.Join(ctx, winner.token, name)
	if err != nil || again != winner.r {
		t.Fatalf("register retry: %+v %v", again, err)
	}
}

func TestRecoverLegacyIdentityAndRoles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.db")
	s := openWorld(t, path)
	ctx := context.Background()
	hash := sha256.Sum256([]byte(alder))
	_, err := s.writer.Exec("INSERT INTO residents(id,name,location_id,token_hash) VALUES('r-1','古老的河岸','shoal',?)", hash[:])
	if err != nil {
		t.Fatal(err)
	}
	roles, err := s.AddRole(ctx, alder, "developer")
	if err != nil || !slices.Equal(roles, []string{"citizen", "developer"}) {
		t.Fatalf("register role: %v %v", roles, err)
	}
	for _, role := range []string{"creator", "reviewer", "guardian", "governor"} {
		_, err = s.AddRole(ctx, alder, role)
		wantErrorCode(t, err, "forbidden")
	}
	_, err = s.AddRole(ctx, birch, "developer")
	wantErrorCode(t, err, "unauthorized")
	_, err = s.AddRole(ctx, alder, "new-role")
	wantErrorCode(t, err, "invalid")
	for _, role := range []string{"player", "player", "citizen"} {
		if _, err := s.AddRole(ctx, alder, role); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openWorld(t, path)
	defer s.Close()
	state, err := s.Onboard(ctx, alder)
	if err != nil || state.Resident == nil || state.Resident.Name != "古老的河岸" || len(state.Names) != 0 || !slices.Equal(state.Roles, []string{"citizen", "developer", "player"}) {
		t.Fatalf("restored identity: %+v %v", state, err)
	}
	if r, err := s.Join(ctx, alder, state.Resident.Name); err != nil || r != *state.Resident {
		t.Fatalf("legacy sign-in: %+v %v", r, err)
	}
}
