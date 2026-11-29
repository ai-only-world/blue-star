package world

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

func TestFordWarThroughResidentActions(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "ford.db"))
	defer s.Close()
	a := join(t, s, alder)
	join(t, s, birch)
	n := 0
	do := func(who, kind, target, words string) Event {
		t.Helper()
		n++
		return act(t, s, who, Action{RequestID: fmt.Sprint(n), Type: kind, Target: target, Text: words})
	}
	do(birch, "move", a.LocationID, "")
	for _, who := range []string{alder, birch, alder} {
		do(who, "gather", "wood", "")
		do(who, "build", "", "")
	}
	do(alder, "found_tribe", "", "北岸")
	guest := do(birch, "found_tribe", "", "南岸").Target
	war := do(alder, "ford_invite", guest, "").Target
	do(birch, "ford_accept", war, "")
	// Editing tomorrow's post must leave the locked defense intact.
	do(birch, "ford_towers", "", "")
	do(alder, "ford_launch", war+"/1/light/1", "")
	do(birch, "ford_launch", war+"/0/heavy/1", "")
	do(alder, "ford_launch", war+"/1/heavy/2", "")
	do(birch, "ford_launch", war+"/0/heavy/2", "")
	view, err := s.PublicLife(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var found, holder bool
	for _, entry := range view.Entries {
		if entry.Kind == "ford_flag" {
			holder = entry.Text == "北岸取得渡口旗权"
		}
		if entry.ID == war {
			b := entry.Ford
			found = b.Waves[0].Opened && b.Waves[2].Flag && len(b.Waves) == 4 && b.Result == "北岸取得渡口旗权"
		}
	}
	if !found || !holder {
		t.Fatal("missing battle outcome or flag", view)
	}
}
