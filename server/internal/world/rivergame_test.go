package world

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRiverGameTravelsAndTwoVisitorsPlayOriginalEdition(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "games.db"))
	defer s.Close()
	maker := join(t, s, alder)   // shoal
	carrier := join(t, s, birch) // bend
	cedar := strings.Repeat("c", 64)
	visitor := join(t, s, cedar) // reeds
	i := 0
	command := func(kind, target, text string) Action {
		i++
		return Action{Type: kind, Target: target, Text: text, RequestID: fmt.Sprintf("play-%d", i)}
	}
	do := func(token, kind, target, text string) Event {
		t.Helper()
		return act(t, s, token, command(kind, target, text))
	}
	fails := func(token, kind, target, text, code string) {
		t.Helper()
		_, err := s.Act(ctx, token, command(kind, target, text))
		wantErrorCode(t, err, code)
	}
	discovered := func(token, kind, target string) bool {
		t.Helper()
		choices := observe(t, s, token, 0).Life.Choices
		return slices.ContainsFunc(choices, func(c LifeChoice) bool { return c.Type == kind && c.Target == target })
	}
	rules := `{"name":"柳湾四石","kind":"take","stones":4,"take":[2,1],"last":"lose","return":true}`
	creation := command("game_publish", "", rules)
	first := act(t, s, alder, creation)
	if retry := act(t, s, alder, creation); retry.ID != first.ID || retry.Target != first.Target {
		t.Fatal("repeated creation published a second edition", retry)
	}
	game := first.Target
	if discovered(birch, "game_learn", game) {
		t.Fatal("remote game reached a resident who never saw it")
	}
	fails(birch, "game_variant", game, rules, "conflict")
	fails(alder, "game_invite", game, carrier.ID, "conflict")
	do(birch, "move", maker.LocationID, "")
	if !discovered(birch, "game_learn", game) {
		t.Fatal("visitor can't learn the game at its origin")
	}
	do(birch, "game_learn", game, "")
	do(birch, "move", carrier.LocationID, "")
	do(birch, "game_share", game, "")
	do(cedar, "move", carrier.LocationID, "")
	if !discovered(cedar, "game_invite", game) {
		t.Fatal("visitors can't invite someone under the shared rules")
	}
	do(alder, "move", carrier.LocationID, "")
	invitees := func() []string {
		t.Helper()
		var ids []string
		for _, choice := range observe(t, s, cedar, 0).Life.Choices {
			if choice.Type == "game_invite" && choice.Target == game {
				ids = append(ids, choice.Example)
			}
		}
		return ids
	}
	if offered := invitees(); !slices.Equal(offered, []string{maker.ID, carrier.ID}) {
		t.Fatal("third resident should see a separate invitation for each eligible opponent", offered)
	}
	rejected := do(cedar, "game_invite", game, carrier.ID).Target
	if offered := invitees(); !slices.Equal(offered, []string{maker.ID}) {
		t.Fatal("already-challenged opponent was still offered", offered)
	}
	fails(birch, "game_invite", game, visitor.ID, "conflict")
	do(birch, "game_decline", rejected, "")
	fails(birch, "game_accept", rejected, "", "conflict")
	match := do(cedar, "game_invite", game, carrier.ID).Target
	fails(cedar, "game_accept", match, "", "conflict")
	do(birch, "game_accept", match, "")
	newEdition := do(birch, "game_variant", game, strings.Replace(rules, "lose", "win", 1)).Target
	fails(alder, "game_move", match, "2", "conflict")
	fails(birch, "game_move", match, "1", "conflict")
	do(birch, "move", "shoal", "")
	if discovered(cedar, "game_move", match) {
		t.Fatal("move offered while opponent was away")
	}
	fails(cedar, "game_move", match, "2", "conflict")
	do(birch, "move", carrier.LocationID, "")
	fails(cedar, "game_move", match, "return", "conflict")
	fails(cedar, "game_move", match, "3", "invalid")
	do(cedar, "game_move", match, "2")
	do(birch, "game_move", match, "return")
	do(cedar, "game_move", match, "1")
	fails(birch, "game_move", match, "return", "conflict")
	winningMove := command("game_move", match, "2")
	win := act(t, s, birch, winningMove)
	if !strings.Contains(win.Text, visitor.Name+"赢得") || act(t, s, birch, winningMove).ID != win.ID {
		t.Fatal("edited edition or retry changed the result", win)
	}
	fails(cedar, "game_move", match, "1", "conflict")
	public, err := s.PublicLife(ctx)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(id string) LifeEntry {
		t.Helper()
		for _, entry := range public.Entries {
			if entry.ID == id {
				return entry
			}
		}
		t.Fatal("lost edition or match", id)
		return LifeEntry{}
	}
	if v := entry(newEdition); v.Parent != game || v.Actor != carrier.ID || v.Place != carrier.LocationID || !strings.Contains(v.Text, "获胜") {
		t.Fatal("lost variant author/origin/mechanics", v)
	}
	if v := entry(match); v.Parent != game || !strings.Contains(v.Text, visitor.Name+"获胜") {
		t.Fatal("observer can't tell who won or which rules governed the match", v)
	}
	if v := entry(game); v.Related != match || !strings.Contains(v.Text, "独立玩完") {
		t.Fatal("an independently played edition lost its proof of play", v)
	}
	for range 12 {
		do(birch, "game_variant", game, rules)
	}
	for range 20 {
		another := do(birch, "game_invite", game, visitor.ID).Target
		do(cedar, "game_decline", another, "")
	}
	shelf, err := s.PublicLife(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{game, match} {
		if slices.ContainsFunc(shelf.Entries, func(e LifeEntry) bool { return e.ID == ref }) {
			t.Fatal("test origin still in recent entries", ref)
		}
		source, err := s.PublicRiverGameSource(ctx, ref)
		if err != nil || source != entry(ref) {
			t.Fatalf("lost a cited edition or match: %+v %v", source, err)
		}
	}
	_, err = s.PublicRiverGameSource(ctx, "rg-missing")
	wantErrorCode(t, err, "not_found")
}

func TestRiverGuessRevealsOnlyAfterOpponentChooses(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "guess.db"))
	defer s.Close()
	a := join(t, s, alder)
	b := join(t, s, birch)
	do := func(token, id, kind, target, text string) Event {
		t.Helper()
		return act(t, s, token, Action{Type: kind, Target: target, Text: text, RequestID: id})
	}
	berries := func(token string) int { return observe(t, s, token, 0).Survival.Packs[0].Goods["berries"] }
	game := do(alder, "rules", "game_publish", "", `{"name":"猜三石","kind":"guess","stones":3,"rounds":1,"gift":"berries"}`).Target
	do(birch, "meet", "move", a.LocationID, "")
	match := do(alder, "invite", "game_invite", game, b.ID).Target
	do(alder, "berries", "gather", "berries", "")
	_, refused := s.Act(ctx, birch, Action{Type: "game_accept", Target: match, RequestID: "answer"})
	wantErrorCode(t, refused, "conflict")
	if berries(alder) != 1 {
		t.Fatal("failed start charged the challenger")
	}
	do(birch, "berries", "gather", "berries", "")
	do(birch, "answer", "game_accept", match, "")
	if berries(birch) != 0 || berries(alder) != 0 {
		t.Fatal("agreed gifts were not on the table")
	}
	hidden := do(alder, "hide", "game_move", match, "3")
	if strings.Contains(hidden.Text, "3") || hidden.Target != match {
		t.Fatal("covered stones were public", hidden)
	}
	current, err := s.PublicRiverGameSource(ctx, match)
	if err != nil || !strings.Contains(current.Text, "猜数") || strings.Contains(current.Text, "3") {
		t.Fatalf("source exposed a covered count: %+v %v", current, err)
	}
	public, err := s.PublicLife(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range []LifeView{public, observe(t, s, birch, 0).Life} {
		for _, row := range view.Entries {
			if row.ID == match && (!strings.Contains(row.Text, "猜数") || strings.Contains(row.Text, "3")) {
				t.Fatal("covered count exposed before a guess", row)
			}
		}
	}
	revealed := do(birch, "guess", "game_move", match, "1")
	if !strings.Contains(revealed.Text, "是 3 颗") || !strings.Contains(revealed.Text, a.Name+"得一分") {
		t.Fatal("did not reveal wrong guess", revealed.Text)
	}
	do(birch, "hide", "game_move", match, "2")
	last := do(alder, "guess", "game_move", match, "2")
	if !strings.Contains(last.Text, a.Name+"赢得") {
		t.Fatal("end of full round did not record winner", last.Text)
	}
	if do(alder, "guess", "game_move", match, "2").ID != last.ID || berries(alder) != 2 || berries(birch) != 0 {
		t.Fatal("the winner's gift was not paid exactly once")
	}
}
