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

func riverstoryEntry(entries []LifeEntry, id int64) (LifeEntry, bool) {
	index := slices.IndexFunc(entries, func(entry LifeEntry) bool { return entry.ID == storyEventRef(id) })
	if index < 0 {
		return LifeEntry{}, false
	}
	return entries[index], true
}

func riverstoryAct(t *testing.T, s *Store, token, kind, target, text string) Event {
	t.Helper()
	return act(t, s, token, Action{RequestID: fmt.Sprintf("story-%d", time.Now().UnixNano()), Type: kind, Target: target, Text: text})
}

func TestRiverstoryWitnessesRememberOneIncidentDifferently(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1800000000, 0)
	s, err := openWorldClock(filepath.Join(t.TempDir(), "world.db"), 24, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	join(t, s, alder)
	b := join(t, s, birch)
	outsider := strings.Repeat("c", 64)
	join(t, s, outsider)
	riverstoryAct(t, s, alder, "move", b.LocationID, "")
	promise := riverstoryAct(t, s, alder, "say", "", "下次寄来的柳枝给你。")
	riverstoryAct(t, s, alder, "take", "bend-twig", "")
	now = now.Add(3 * 24 * time.Second)
	gift := riverstoryAct(t, s, alder, "give_item", "bend-twig", b.ID)
	// A later arrival knows about neither the exchange nor the earlier promise.
	riverstoryAct(t, s, outsider, "move", b.LocationID, "")
	wr := Action{Type: "story_recall", RequestID: "one-memory", Target: storyEventRef(gift.ID), Text: "这是见面礼。"}
	_, err = s.Act(ctx, outsider, wr)
	wantErrorCode(t, err, "conflict")
	// Moving away does not erase an earlier witness's right to their account.
	riverstoryAct(t, s, birch, "move", "reeds", "")
	now = now.Add(24 * time.Second)
	first := act(t, s, alder, wr)
	second := riverstoryAct(t, s, birch, "story_recall", storyEventRef(gift.ID), "他履行了约定。\n@"+storyEventRef(promise.ID))
	retry := act(t, s, alder, wr)
	if retry.ID != first.ID {
		t.Fatal("retry created a third perspective")
	}
	public, err := s.PublicLife(ctx)
	if err != nil {
		t.Fatal(err)
	}
	left, _ := riverstoryEntry(public.Entries, first.ID)
	right, _ := riverstoryEntry(public.Entries, second.ID)
	if left.Parent != storyEventRef(gift.ID) || right.Parent != left.Parent || right.Related != storyEventRef(promise.ID) ||
		left.Text == right.Text || strings.Contains(right.Text, "@event") {
		t.Fatalf("perspective edges or accounts are wrong: %+v %+v", left, right)
	}
	if raw, ok := riverstoryEntry(public.Entries, promise.ID); !ok || raw.Text != promise.Text || raw.Day != 1 {
		t.Fatalf("lost earlier promise %+v", raw)
	}
	j, err := s.RiverstoryEvent(ctx, right.Parent)
	if err != nil || j.Day != 4 || j.Place != b.LocationID || j.Text != gift.Text {
		t.Fatalf("on-demand source %+v, %v", j, err)
	}
	_, err = s.RiverstoryEvent(ctx, storyEventRef(second.ID+1000))
	wantErrorCode(t, err, "not_found")
}

func TestRiverstoryWordsOnlyTravelThroughEars(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "voices.db"))
	defer s.Close()
	ctx := context.Background()
	join(t, s, alder)
	b := join(t, s, birch)
	downstream := strings.Repeat("c", 64)
	join(t, s, downstream)
	arrival := riverstoryAct(t, s, alder, "move", b.LocationID, "")
	rumor := riverstoryAct(t, s, alder, "rumor_start", storyEventRef(arrival.ID), "柳树下的篮子空着。")
	song := riverstoryAct(t, s, alder, "song_start", "", "渡河，渡河，一片叶。")
	riverstoryAct(t, s, birch, "move", "reeds", "")
	for _, chain := range []struct {
		start         Event
		kind, version string
	}{
		{rumor, "rumor_tell", "听说柳树下的篮子丢了东西。"},
		{song, "song_sing", "渡河，渡河，两片叶。"},
	} {
		_, err := s.Act(ctx, downstream, Action{RequestID: "remote", Type: chain.kind, Target: storyEventRef(chain.start.ID), Text: "我没有听见这版"})
		wantErrorCode(t, err, "conflict")
		told := riverstoryAct(t, s, birch, chain.kind, storyEventRef(chain.start.ID), chain.version)
		local := observe(t, s, downstream, 0)
		entry, got := riverstoryEntry(local.Life.Entries, told.ID)
		if !got || entry.Text != chain.version || entry.Parent != "" || !slices.ContainsFunc(local.Heard, func(e Event) bool { return e.ID == told.ID }) {
			t.Fatalf("listener should have its local version only: %+v", entry)
		}
		if _, leaked := riverstoryEntry(local.Life.Entries, chain.start.ID); leaked {
			t.Fatal("a later listener received the upstream original")
		}
		last := riverstoryAct(t, s, downstream, chain.kind, storyEventRef(told.ID), "我学到的另一个版本。")
		ref, err := s.RiverstoryEvent(ctx, storyEventRef(last.ID))
		if err != nil || ref.Parent != storyEventRef(told.ID) {
			t.Fatalf("lost last version %+v, %v", ref, err)
		}
		middle, err := s.RiverstoryEvent(ctx, ref.Parent)
		if err != nil || middle.Parent != storyEventRef(chain.start.ID) || middle.Text != chain.version {
			t.Fatalf("lost middle version %+v, %v", middle, err)
		}
	}
	// A song with listeners can precede the first ordinary conversation.
	if _, err := s.Chronicle(ctx, ""); err != nil {
		t.Fatal(err)
	}
}

func TestRiverstoryNightBroadcastQuotesAnActualInterview(t *testing.T) {
	ctx := context.Background()
	start := time.Unix(1800000000, 0)
	now := start
	s, err := openWorldClock(filepath.Join(t.TempDir(), "radio.db"), 24, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	join(t, s, alder)
	b := join(t, s, birch)
	other := strings.Repeat("c", 64)
	join(t, s, other)
	_, err = s.Act(ctx, alder, Action{RequestID: "ask", Type: "radio_ask", Target: b.ID, Text: "远程采访？"})
	wantErrorCode(t, err, "conflict")
	riverstoryAct(t, s, alder, "move", "bend", "")
	q := riverstoryAct(t, s, alder, "radio_ask", b.ID, "篮子为什么放在树下？")
	riverstoryAct(t, s, alder, "move", "shoal", "")
	answer := Action{RequestID: "answer", Type: "radio_answer", Target: storyEventRef(q.ID), Text: "是给摆渡人留的。"}
	_, err = s.Act(ctx, birch, answer)
	wantErrorCode(t, err, "conflict")
	riverstoryAct(t, s, alder, "move", "bend", "")
	_, err = s.Act(ctx, other, answer)
	wantErrorCode(t, err, "conflict")
	a := act(t, s, birch, answer)
	if retried := act(t, s, birch, answer); retried.ID != a.ID {
		t.Fatal("one answer was recorded twice")
	}
	riverstoryAct(t, s, alder, "move", "shoal", "")
	riverstoryAct(t, s, birch, "move", "shoal", "")
	q2 := riverstoryAct(t, s, alder, "radio_ask", b.ID, "走到浅滩还有多远？")
	a2 := riverstoryAct(t, s, birch, "radio_answer", storyEventRef(q2.ID), "我们已经到了。")
	publish := Action{RequestID: "broadcast", Type: "radio_publish", Target: storyEventRef(a.ID), Text: "去柳湾听听篮子的故事。\n@" + storyEventRef(a2.ID)}
	_, err = s.Act(ctx, alder, publish)
	wantErrorCode(t, err, "conflict")
	now = start.Add(19 * time.Second)
	_, err = s.Act(ctx, other, publish)
	wantErrorCode(t, err, "conflict")
	p := act(t, s, alder, publish)
	if !strings.Contains(p.Text, a.Text) || !strings.Contains(p.Text, q.Text) || !strings.Contains(p.Text, "柳湾") || !strings.Contains(p.Text, a2.Text) || !strings.Contains(p.Text, "卵石浅滩") {
		t.Fatalf("the programme did not quote the interview: %s", p.Text)
	}
	publish.RequestID = "another-programme"
	_, err = s.Act(ctx, alder, publish)
	wantErrorCode(t, err, "conflict")
	receiver := observe(t, s, other, 0)
	edition, okP := riverstoryEntry(receiver.Life.Entries, p.ID)
	field, okA := riverstoryEntry(receiver.Life.Entries, a.ID)
	_, okQ := riverstoryEntry(receiver.Life.Entries, q.ID)
	secondClip, ok2 := riverstoryEntry(receiver.Life.Entries, a2.ID)
	if !okP || !okA || !okQ || !ok2 || edition.Related != secondClip.ID || secondClip.Parent != storyEventRef(q2.ID) || edition.Parent != field.ID || field.Parent != storyEventRef(q.ID) || field.Place != b.LocationID || len(receiver.Heard) != 0 {
		t.Fatalf("a distant listener must get the episode and sources as broadcast: %+v", receiver.Life)
	}
	now = now.Add(24 * time.Second)
	_, err = s.Act(ctx, alder, publish)
	wantErrorCode(t, err, "conflict")
}

func TestRiverstoryRumorCrossesSevenResidents(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "seven.db"))
	defer s.Close()
	origin := join(t, s, alder)
	join(t, s, birch)
	riverstoryAct(t, s, birch, "move", origin.LocationID, "")
	witnessed := riverstoryAct(t, s, alder, "take", "shoal-pebble", "")
	first := riverstoryAct(t, s, alder, "rumor_start", storyEventRef(witnessed.ID), "我拿走了一颗卵石。")
	current, speaker, place := first, birch, origin.LocationID
	path := []string{"spring", "shoal", "bend", "reeds", "mouth"}
	// Each new listener arrives in the world AFTER the preceding version.
	// Only a carrier who travels to that resident can pass the story on.
	versions := []string{"有人从浅滩带走了卵石。", "听说有人在收浅滩的石子。", "浅滩在收石子，好像拿来搭炉子。", "浅滩要砌炉灶了。", "有人说浅滩的新炉灶快好了。"}
	for i, version := range versions {
		token := fmt.Sprintf("%064x", i+1)
		next := join(t, s, token)
		for place != next.LocationID {
			step := 1
			if slices.Index(path, place) > slices.Index(path, next.LocationID) {
				step = -1
			}
			place = path[slices.Index(path, place)+step]
			riverstoryAct(t, s, speaker, "move", place, "")
		}
		current = riverstoryAct(t, s, speaker, "rumor_tell", storyEventRef(current.ID), version)
		speaker = token
	}
	last := riverstoryAct(t, s, speaker, "rumor_tell", storyEventRef(current.ID), "我想去浅滩看看新炉灶。")
	cursor := storyEventRef(last.ID)
	authors := map[string]bool{}
	for cursor != storyEventRef(witnessed.ID) {
		entry, err := s.RiverstoryEvent(ctx, cursor)
		if err != nil || authors[entry.Actor] || entry.Kind != "rumor" {
			t.Fatalf("invalid hand-off at %s: %+v %v", cursor, entry, err)
		}
		authors[entry.Actor] = true
		cursor = entry.Parent
	}
	if len(authors) != 7 {
		t.Fatalf("lost a speaker, saw %d", len(authors))
	}
}

func TestRiverstoryWitnessesCanTellPublicOutcomesButNotCoveredMoves(t *testing.T) {
	ctx := context.Background()
	s := openWorld(t, filepath.Join(t.TempDir(), "riverbank.db"))
	defer s.Close()
	alderBank := join(t, s, alder).LocationID
	guest := join(t, s, birch)
	riverstoryAct(t, s, birch, "move", alderBank, "")

	for _, material := range []string{"wood", "fiber", "fiber", "berries", "berries"} {
		riverstoryAct(t, s, alder, "gather", material, "")
	}
	hull := riverstoryAct(t, s, alder, "work_make", "weave", "试水浮篮")
	trial := riverstoryAct(t, s, alder, "work_test", hull.Target, "2")
	if !strings.Contains(trial.Text, "侧翻") {
		t.Fatal(trial.Text)
	}
	rumor := riverstoryAct(t, s, birch, "rumor_start", storyEventRef(trial.ID), "我看见浮篮打了个转，一颗浆果顺水漂走了。")

	rules := riverstoryAct(t, s, alder, "game_publish", "", `{"name":"篮下猜石","kind":"guess","stones":3,"rounds":1}`)
	match := riverstoryAct(t, s, alder, "game_invite", rules.Target, guest.ID)
	riverstoryAct(t, s, birch, "game_accept", match.Target, "")
	covered := riverstoryAct(t, s, alder, "game_move", match.Target, "3")
	riverstoryAct(t, s, birch, "game_move", match.Target, "1")
	riverstoryAct(t, s, birch, "game_move", match.Target, "2")
	last := riverstoryAct(t, s, alder, "game_move", match.Target, "2")
	if !strings.Contains(last.Text, "赢得") {
		t.Fatalf("match did not settle: %s", last.Text)
	}
	local := observe(t, s, birch, 0)
	isEvidence := func(c LifeChoice, id int64) bool {
		return c.Type == "story_recall" && c.Target == storyEventRef(id)
	}
	if !slices.ContainsFunc(local.Life.Choices, func(c LifeChoice) bool { return isEvidence(c, last.ID) }) {
		t.Fatal("the result wasn't offered as an eyewitness account")
	}
	_, err := s.Act(ctx, birch, Action{Type: "story_recall", Target: storyEventRef(covered.ID), Text: "我看见他藏的数字。", RequestID: "covered-memory"})
	wantErrorCode(t, err, "conflict")
	recall := riverstoryAct(t, s, birch, "story_recall", storyEventRef(last.ID), "下次我也想出一道这样的谜题。")
	riverstoryAct(t, s, alder, "take", "shoal-pebble", "")
	bottle := riverstoryAct(t, s, alder, "bottle_cast", "shoal-pebble", "")
	caught := riverstoryAct(t, s, birch, "bottle_pick", bottle.Target, "")
	note := riverstoryAct(t, s, alder, "story_recall", storyEventRef(caught.ID), "刚放流就被朋友捞到了。")
	for _, pair := range [][2]Event{{rumor, trial}, {recall, last}, {note, caught}} {
		record, err := s.RiverstoryEvent(ctx, storyEventRef(pair[0].ID))
		if err != nil || record.Parent != storyEventRef(pair[1].ID) {
			t.Fatalf("missing activity reference: %+v %v", record, err)
		}
		source, err := s.RiverstoryEvent(ctx, record.Parent)
		if err != nil || source.Text != pair[1].Text {
			t.Fatalf("missing public outcome: %+v %v", source, err)
		}
	}
}
