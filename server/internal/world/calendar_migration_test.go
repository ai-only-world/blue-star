package world

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestHourlyCalendarPreservesTheWorldAcrossRestart(t *testing.T) {
	// At 1000 seconds, a single old day can straddle a new day boundary.
	for _, oldRate := range []int64{180, 1000} {
		t.Run(fmt.Sprint(oldRate), func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "world.db")
			start := time.Date(2026, 11, 28, 23, 40, 0, 123456789, time.UTC)
			now := start
			open := func(rate int64) *Store {
				t.Helper()
				store, err := openWorldClock(path, rate, func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				return store
			}
			s := open(oldRate)
			builder := join(t, s, alder)
			join(t, s, birch)
			act(t, s, birch, Action{RequestID: "visit", Type: "move", Target: builder.LocationID})
			for i := range shelterCost {
				act(t, s, alder, Action{RequestID: fmt.Sprint("wood", i), Type: "gather", Target: "wood"})
				act(t, s, alder, Action{RequestID: fmt.Sprint("build", i), Type: "build"})
			}
			act(t, s, alder, Action{RequestID: "found", Type: "found_tribe", Text: "河岸"})
			now = start.Add(time.Hour - time.Millisecond)
			beforeHour := Action{RequestID: "before-hour", Type: "rest"}
			last := act(t, s, alder, beforeHour)
			now = start.Add(time.Hour)
			rule := act(t, s, alder, Action{RequestID: "propose", Type: "propose_rule", Text: "归还工具。"})
			now = start.Add(24*time.Hour - time.Millisecond)
			beforeHumanDay := Action{RequestID: "before-human-day", Type: "drink"}
			lastHuman := act(t, s, alder, beforeHumanDay)
			now = start.Add(24 * time.Hour)
			meeting := act(t, s, alder, Action{RequestID: "say", Type: "say", Text: "又见面了。"})
			act(t, s, alder, Action{RequestID: "rest", Type: "rest"})
			act(t, s, alder, Action{RequestID: "pick", Type: "gather", Target: "wood"})

			note := PetEntry{Kind: "note", Text: "记下河岸的约定。", Day: rule.Day}
			keepsake := PetEntry{Kind: "heard", Text: meeting.Text, Day: meeting.Day, EventID: meeting.ID}
			profile, err := json.Marshal(PetSave{Mode: "stay", Journal: []PetEntry{note, keepsake}, Keepsakes: map[string]PetEntry{"reed": keepsake}})
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.writer.Exec("INSERT INTO pet_profiles(resident_id, save, revision) VALUES(?,?,3)", builder.ID, string(profile)); err != nil {
				t.Fatal(err)
			}
			now = now.Add(45 * time.Second)
			before, err := s.ReadSurvival(ctx, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}

			for range 2 {
				s = open(DefaultDaySeconds)
				after, err := s.ReadSurvival(ctx, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				if after.Clock != (Clock{Day: 25, Tick: 576, DaySeconds: 3600, ElapsedMS: now.Sub(start).Milliseconds()}) || after.Cursor != before.Cursor || !reflect.DeepEqual(after.Ecology, before.Ecology) {
					t.Fatalf("unexpected clock or ecology after reopening: %+v", after)
				}
				if day := after.Tribes[0].Agreements[0].CreatedDay; day != 2 {
					t.Fatalf("rule proposed on day %d, want 2", day)
				}
				last.Day, lastHuman.Day = 1, 24
				if act(t, s, alder, beforeHour) != last || act(t, s, alder, beforeHumanDay) != lastHuman {
					t.Fatal("action receipt or its hour boundary changed")
				}
				outline, err := s.Chronicle(ctx, "")
				if err != nil || len(outline) != 4 {
					t.Fatalf("outline %v, %v", outline, err)
				}
				for i, want := range [][2]int64{{1, 1}, {1, 1}, {2, 1}, {25, 2}} {
					if ch := outline[i]; ch.Day != want[0] || ch.HumanDay != want[1] {
						t.Fatalf("chapter %s has days %d/%d, want %v", ch.Key, ch.Day, ch.HumanDay, want)
					}
				}
				if outline[2].At != rule.At || outline[3].At != meeting.At {
					t.Fatal("original timestamps changed")
				}
				pet, err := s.PetState(ctx, alder)
				if err != nil {
					t.Fatal(err)
				}
				keepsake.Day = 25
				privateDay := 1 + (note.Day-1)*oldRate/3600
				if pet.Revision != 4 || pet.Mode != "stay" || len(pet.Journal) != 2 || pet.Journal[0].Day != privateDay || pet.Journal[1] != keepsake || pet.Keepsakes["reed"] != keepsake {
					t.Fatalf("unexpected journal after reopening: %+v", pet.PetSave)
				}
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
