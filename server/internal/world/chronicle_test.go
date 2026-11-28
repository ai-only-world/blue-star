package world

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestChronicleCalendarIncludesOrdinaryActionsOnLaterDays(t *testing.T) {
	ctx := context.Background()
	start := time.Unix(1800000000, 0)
	now := start
	s, err := openWorldClock(filepath.Join(t.TempDir(), "calendar.db"), DefaultDaySeconds, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	join(t, s, alder)
	now = start.Add(4 * time.Hour)
	for i := range 51 {
		act(t, s, alder, Action{RequestID: fmt.Sprint(i), Type: "say", Text: "看见河边的脚印。"})
	}
	calendar, err := s.ChronicleCalendar(ctx, 2, 5)
	if err != nil || calendar.Clock.Day != 5 || len(calendar.Chapters) != 1 || len(calendar.Activity) != 1 || calendar.Activity[5] != 51 {
		t.Fatalf("unexpected calendar: %+v, %v", calendar, err)
	}
	after := int64(0)
	empty, err := s.EventHistory(ctx, HistoryFilter{Day: 4}, nil, &after)
	if err != nil || empty.Events == nil || len(empty.Events) != 0 || empty.HasMore {
		t.Fatalf("expected an empty fourth day: %+v, %v", empty, err)
	}
	filter := HistoryFilter{Day: 5}
	first, err := s.EventHistory(ctx, filter, nil, &after)
	if err != nil || len(first.Events) != 50 || !first.HasMore || first.Events[0].Day != 5 || first.Events[0].ID != 2 {
		t.Fatalf("unexpected first page: %+v, %v", first, err)
	}
	last, err := s.EventHistory(ctx, filter, nil, &first.Cursor)
	if err != nil || len(last.Events) != 1 || last.HasMore || last.Events[0].ID != first.Cursor+1 {
		t.Fatalf("unexpected final page: %+v, %v", last, err)
	}
}

func TestChronicleFollowsRecordedMilestones(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "chronicle.db"))
	defer s.Close()
	ctx := context.Background()
	read := func(key string) []ChronicleChapter {
		t.Helper()
		chapters, err := s.Chronicle(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return chapters
	}
	first := join(t, s, alder)
	second := join(t, s, birch)
	n := 0
	do := func(token, kind, target, text string) Event {
		t.Helper()
		n++
		return act(t, s, token, Action{RequestID: fmt.Sprint(n), Type: kind, Target: target, Text: text})
	}
	do(alder, "say", "", "还没看到其他人。")
	do(alder, "gather", "wood", "")
	firstBuild := do(alder, "build", "", "")
	if outline := read(""); len(outline) != 1 || outline[0].Key != "arrival" || outline[0].Events != nil {
		t.Fatalf("unfinished camp or unheard speech in outline: %+v", outline)
	}

	do(birch, "move", first.LocationID, "")
	do(birch, "gather", "wood", "")
	secondBuild := do(birch, "build", "", "")
	do(alder, "gather", "wood", "")
	complete := do(alder, "build", "", "")
	founder := do(alder, "found_tribe", "", "河岸")
	proposal := do(alder, "propose_rule", "", "出发前留下水。")
	do(birch, "join_tribe", founder.Target, "")
	vote := do(birch, "endorse_rule", proposal.Target, "")
	retractVote := do(birch, "withdraw_rule", proposal.Target, "")
	retractRule := do(alder, "withdraw_rule", proposal.Target, "")
	do(alder, "propose_rule", "", "另一条约定")

	speech := do(alder, "say", "", "浅滩可以通行。")
	reply := do(birch, "say", "", "河水到脚边。")
	depart := do(alder, "move", second.LocationID, "")
	for range 55 {
		do(alder, "say", "", "沿岸行走。")
	}

	outline := read("")
	keys := []string{}
	for _, ch := range outline {
		keys = append(keys, ch.Key)
		if ch.Day == 0 || ch.At == "" || ch.Summary == "" || ch.Place == "" || ch.Events != nil {
			t.Fatalf("invalid outline entry: %+v", ch)
		}
	}
	if !slices.Equal(keys, []string{"arrival", "camp", "agreement", "encounter"}) {
		t.Fatalf("chapter order %v", keys)
	}
	if !strings.Contains(outline[3].Summary, second.Name) || !strings.Contains(outline[3].Summary, first.Name) {
		t.Fatal(outline[3].Summary)
	}
	for key, want := range map[string][]int64{
		"arrival":   {outline[0].EventID, depart.ID},
		"camp":      {firstBuild.ID, secondBuild.ID, complete.ID},
		"agreement": {founder.ID, proposal.ID, vote.ID, retractVote.ID, retractRule.ID},
		"encounter": {speech.ID, reply.ID},
	} {
		chapter := read(key)[0]
		ids := []int64{}
		for _, e := range chapter.Events {
			ids = append(ids, e.ID)
		}
		if !slices.Equal(ids, want) {
			t.Errorf("%s: got %v, want %v", key, ids, want)
		}
	}
}

func TestChronicleKeepsSeparateEncountersApart(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "encounter.db"))
	defer s.Close()
	a := join(t, s, alder)
	b := join(t, s, birch)
	act(t, s, birch, Action{RequestID: "arrive", Type: "move", Target: a.LocationID})
	first := act(t, s, alder, Action{RequestID: "speech", Type: "say", Text: "浅滩见。"})
	act(t, s, birch, Action{RequestID: "leave", Type: "move", Target: b.LocationID})
	act(t, s, birch, Action{RequestID: "return", Type: "move", Target: a.LocationID})
	act(t, s, birch, Action{RequestID: "later", Type: "say", Text: "我回来了。"})
	chapters, err := s.Chronicle(context.Background(), "encounter")
	if err != nil || len(chapters) != 1 || len(chapters[0].Events) != 1 || chapters[0].Events[0] != first {
		t.Fatalf("later meeting counted as a reply: %+v, %v", chapters, err)
	}
}
