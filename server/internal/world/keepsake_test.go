package world

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func keepsakeVisible(entries []LifeEntry, id string) (LifeEntry, bool) {
	for _, e := range entries {
		if e.ID == id {
			return e, true
		}
	}
	return LifeEntry{}, false
}

func keepsakePublic(t *testing.T, s *Store) LifeView {
	t.Helper()
	v, err := s.PublicLife(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func keepsakeRefused(t *testing.T, s *Store, token string, a Action) {
	t.Helper()
	_, err := s.Act(context.Background(), token, a)
	wantErrorCode(t, err, "conflict")
}

func keepsakePrivate(t *testing.T, data any, hidden ...string) {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range hidden {
		if strings.Contains(string(raw), text) {
			t.Fatalf("private text %q was visible", text)
		}
	}
}

func TestKeepsakeGiftSharedOnceAndReunion(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	ctx := context.Background()
	host := join(t, s, alder)
	recipient := join(t, s, birch)
	helperToken := strings.Repeat("c", 64)
	helper := join(t, s, helperToken)
	act(t, s, alder, Action{RequestID: "take", Type: "take", Target: "shoal-pebble"})
	act(t, s, helperToken, Action{RequestID: "take", Type: "take", Target: "reeds-stalk"})
	act(t, s, alder, Action{RequestID: "meet", Type: "move", Target: recipient.LocationID})
	act(t, s, helperToken, Action{RequestID: "meet", Type: "move", Target: recipient.LocationID})
	gift := act(t, s, alder, Action{RequestID: "start", Type: "gift_prepare", Target: recipient.ID, Text: "给你一把过冬的钥匙"})
	if gift.Target == recipient.ID || gift.Target == "" {
		t.Fatal("public result must use a gift envelope")
	}
	act(t, s, alder, Action{RequestID: "invite", Type: "gift_invite", Target: gift.Target, Text: helper.ID})
	keepsakeRefused(t, s, helperToken, Action{RequestID: "uninvited", Type: "gift_add", Target: gift.Target, Text: "reeds-stalk"})
	act(t, s, helperToken, Action{RequestID: "yes", Type: "gift_join", Target: gift.Target})
	act(t, s, alder, Action{RequestID: "stash", Type: "gift_add", Target: gift.Target, Text: "shoal-pebble｜白石纪念"})
	stash := Action{RequestID: "stash", Type: "gift_add", Target: gift.Target, Text: "reeds-stalk｜冬日盛宴"}
	added := act(t, s, helperToken, stash)
	if act(t, s, helperToken, stash) != added {
		t.Fatal("repeated contribution")
	}
	for _, tok := range []string{alder, helperToken} {
		if got := observe(t, s, tok, 0).Inventory; len(got) != 0 {
			t.Fatalf("contributed item still carried: %+v", got)
		}
	}
	snapshot, err := s.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	keepsakePrivate(t, snapshot, "冬日盛宴", "过冬的钥匙", "白石纪念")
	keepsakePrivate(t, keepsakePublic(t, s), "冬日盛宴", "过冬的钥匙", "白石纪念", gift.Target)
	if _, ok := keepsakeVisible(observe(t, s, birch, 0).Life.Entries, gift.Target); ok {
		t.Fatal("recipient knew the surprise before wrapping")
	}
	act(t, s, alder, Action{RequestID: "wrap", Type: "gift_wrap", Target: gift.Target})
	keepsakeRefused(t, s, helperToken, Action{RequestID: "steal", Type: "gift_open", Target: gift.Target})
	act(t, s, birch, Action{RequestID: "leave", Type: "move", Target: host.LocationID})
	keepsakeRefused(t, s, birch, Action{RequestID: "remote", Type: "gift_open", Target: gift.Target})
	act(t, s, birch, Action{RequestID: "back", Type: "move", Target: recipient.LocationID})
	unopened := observe(t, s, birch, 0).Life
	keepsakePrivate(t, unopened, "过冬的钥匙", "冬日盛宴", "白石纪念")
	if !slices.ContainsFunc(unopened.Choices, func(c LifeChoice) bool { return c.Type == "gift_open" && c.Target == gift.Target }) {
		t.Fatal("no wrapped present at recipient's feet")
	}
	collect := Action{RequestID: "unwrap", Type: "gift_open", Target: gift.Target}
	result := act(t, s, birch, collect)
	if result != act(t, s, birch, collect) {
		t.Fatal("gift claimed twice")
	}
	if got := observe(t, s, birch, 0).Inventory; len(got) != 2 {
		t.Fatalf("gift contents missing: %+v", got)
	}
	keepsakeRefused(t, s, birch, Action{RequestID: "unwrap-again", Type: "gift_open", Target: gift.Target})
	beforeStory, _ := keepsakeVisible(observe(t, s, birch, 0).Life.Entries, gift.Target)
	if !strings.Contains(beforeStory.Text, "过冬的钥匙") || strings.Contains(beforeStory.Text, "冬日盛宴") {
		t.Fatalf("wrong reveal: %+v", beforeStory)
	}
	act(t, s, birch, Action{RequestID: "talk", Type: "gift_story", Target: gift.Target, Text: helper.ID})
	after, _ := keepsakeVisible(observe(t, s, birch, 0).Life.Entries, gift.Target)
	if !strings.Contains(after.Text, "冬日盛宴") || !strings.Contains(after.Text, helper.Name) || strings.Contains(after.Text, "白石纪念") {
		t.Fatalf("only the contributor met should tell their story: %+v", after)
	}
}

func TestKeepsakeRiddleFollowsPhysicalTrail(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "world.db"))
	defer s.Close()
	join(t, s, alder)
	join(t, s, birch)
	act(t, s, alder, Action{RequestID: "take", Type: "take", Target: "shoal-pebble"})
	hide := act(t, s, alder, Action{RequestID: "hide", Type: "riddle_hide", Target: "shoal-pebble", Text: "柳边的圆影｜虹色蚌"})
	act(t, s, alder, Action{RequestID: "first", Type: "move", Target: "bend"})
	act(t, s, alder, Action{RequestID: "mark1", Type: "riddle_mark", Target: hide.Target, Text: "回到浅滩，答案是虹色蚌。"})
	act(t, s, alder, Action{RequestID: "second", Type: "move", Target: "reeds"})
	act(t, s, alder, Action{RequestID: "mark2", Type: "riddle_mark", Target: hide.Target, Text: "柳湾的柳树下还有一枚。"})
	act(t, s, alder, Action{RequestID: "ready", Type: "riddle_publish", Target: hide.Target})
	keepsakePrivate(t, keepsakePublic(t, s), "虹色蚌", "柳树下还有一枚", "shoal-pebble")
	reader := observe(t, s, birch, 0).Life
	if _, ok := keepsakeVisible(reader.Entries, hide.Target); ok {
		t.Fatal("skipped to middle clue")
	}
	keepsakeRefused(t, s, birch, Action{RequestID: "read-first-at-wrong-place", Type: "riddle_read", Target: hide.Target})
	reply := Action{RequestID: "write-back", Type: "riddle_reply", Target: hide.Target, Text: "我看见了更早的水鸟爪印。"}
	keepsakeRefused(t, s, birch, reply)
	act(t, s, birch, Action{RequestID: "down", Type: "move", Target: "reeds"})
	keepsakePrivate(t, observe(t, s, birch, 0).Life, "虹色蚌", "柳树下还有一枚")
	act(t, s, birch, Action{RequestID: "read-outer", Type: "riddle_read", Target: hide.Target})
	firstMark, _ := keepsakeVisible(observe(t, s, birch, 0).Life.Entries, hide.Target)
	if !strings.Contains(firstMark.Text, "柳树下还有一枚") || strings.Contains(firstMark.Text, "虹色蚌") {
		t.Fatal("seeker learned the wrong clue")
	}
	canReply := func(c LifeChoice) bool { return c.Type == reply.Type && c.Target == hide.Target }
	if !slices.ContainsFunc(observe(t, s, birch, 0).Life.Choices, canReply) {
		t.Fatal("seeker cannot reply after following the trail")
	}
	sent := act(t, s, birch, reply)
	if sent != act(t, s, birch, reply) {
		t.Fatal("retry duplicated a reply")
	}
	reply.RequestID = "write-again"
	keepsakeRefused(t, s, birch, reply)
	if slices.ContainsFunc(observe(t, s, birch, 0).Life.Choices, canReply) {
		t.Fatal("already answered riddle offered another reply")
	}
	if !slices.ContainsFunc(observe(t, s, alder, 0).Life.Entries, func(e LifeEntry) bool { return e.Parent == hide.Target && e.Text == reply.Text }) {
		t.Fatal("author did not receive the discovery while the riddle was still open")
	}
	onlooker := strings.Repeat("d", 64)
	join(t, s, onlooker)
	keepsakePrivate(t, observe(t, s, onlooker, 0), reply.Text)
	keepsakePrivate(t, keepsakePublic(t, s), reply.Text)
	page, err := s.Events(context.Background(), sent.ID-1)
	if err != nil {
		t.Fatal(err)
	}
	keepsakePrivate(t, page, reply.Text)
	act(t, s, birch, Action{RequestID: "pass", Type: "move", Target: "bend"})
	act(t, s, birch, Action{RequestID: "cheat", Type: "move", Target: "shoal"})
	open := Action{RequestID: "solve", Type: "riddle_solve", Target: hide.Target, Text: "虹色蚌"}
	keepsakeRefused(t, s, birch, open)
	act(t, s, birch, Action{RequestID: "back", Type: "move", Target: "bend"})
	act(t, s, birch, Action{RequestID: "read-inner", Type: "riddle_read", Target: hide.Target})
	keepsakeRefused(t, s, birch, open)
	act(t, s, birch, Action{RequestID: "dig", Type: "move", Target: "shoal"})
	keepsakeRefused(t, s, birch, Action{RequestID: "miss", Type: "riddle_solve", Target: hide.Target, Text: "河蟹"})
	ev := act(t, s, birch, open)
	if ev != act(t, s, birch, open) {
		t.Fatal("repeat claimed twice")
	}
	if inventory := observe(t, s, birch, 0).Inventory; len(inventory) != 1 || inventory[0].ID != "shoal-pebble" {
		t.Fatal("treasure did not return with its original ID")
	}
	entry, ok := keepsakeVisible(keepsakePublic(t, s).Entries, hide.Target)
	if !ok || !strings.Contains(entry.Text, "虹色蚌") {
		t.Fatal("solved riddle missing")
	}
}

func TestKeepsakeFutureLetterWaitsForAnInterpretation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "world.db")
	start := time.Unix(1800000000, 0)
	now := start
	open := func() *Store {
		s, err := openWorldClock(path, DefaultDaySeconds, func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	defer func() { s.Close() }()
	join(t, s, alder)
	join(t, s, birch)
	act(t, s, alder, Action{RequestID: "take", Type: "take", Target: "shoal-branch"})
	act(t, s, birch, Action{RequestID: "meet", Type: "move", Target: "shoal"})
	seal := Action{RequestID: "seal", Type: "letter_seal", Target: "shoal-branch", Text: "100｜木纹指向上游｜我那天在等一个迟到的朋友"}
	letter := act(t, s, alder, seal)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open()
	if act(t, s, alder, seal) != letter {
		t.Fatal("retry after reopening changed the envelope")
	}
	read := Action{RequestID: "read", Type: "letter_interpret", Target: letter.Target, Text: "这里曾是约定见面的地方"}
	now = start.Add(99 * time.Hour)
	keepsakeRefused(t, s, birch, read)
	keepsakePrivate(t, observe(t, s, birch, 0).Life, "木纹指向上游", "迟到的朋友")
	act(t, s, birch, Action{RequestID: "rest-away", Type: "rest"})
	act(t, s, birch, Action{RequestID: "away", Type: "move", Target: "bend"})
	now = start.Add(100 * time.Hour)
	keepsakeRefused(t, s, birch, read)
	keepsakeRefused(t, s, alder, read)
	act(t, s, birch, Action{RequestID: "rest-back", Type: "rest"})
	act(t, s, birch, Action{RequestID: "back", Type: "move", Target: "shoal"})
	entry, ok := keepsakeVisible(observe(t, s, birch, 0).Life.Entries, letter.Target)
	if !ok || !strings.Contains(entry.Text, "木纹指向上游") || strings.Contains(entry.Text, "迟到的朋友") {
		t.Fatal("wrong contents at unlock")
	}
	keepsakePrivate(t, keepsakePublic(t, s), "木纹指向上游", "迟到的朋友")
	opened := act(t, s, birch, read)
	if act(t, s, birch, read) != opened {
		t.Fatal("retried interpretation produced a second event")
	}
	result, _ := keepsakeVisible(keepsakePublic(t, s).Entries, letter.Target)
	if !strings.Contains(result.Text, "约定见面的地方") || !strings.Contains(result.Text, "等一个迟到的朋友") {
		t.Fatalf("observer cannot compare the two readings: %+v", result)
	}
	if items := observe(t, s, birch, 0).Inventory; len(items) != 1 || items[0].ID != "shoal-branch" {
		t.Fatal("sealed object was not delivered to the reader")
	}
}
