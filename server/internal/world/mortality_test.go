package world

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var lifeTestRequest atomic.Int64

func nextRequest() int64 { return lifeTestRequest.Add(1) }

func TestMortalLifeRescueCustodyAndReadOnlyHistory(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(1800000000, 0)
	path := filepath.Join(t.TempDir(), "valley.db")
	s, err := openWorldClock(path, 3600, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	teacher := join(t, s, alder)
	pupil := join(t, s, birch)
	thirdKey := strings.Repeat("e", 64)
	third := join(t, s, thirdKey)
	call := func(token, typ, target, words string) Event {
		return act(t, s, token, Action{RequestID: fmt.Sprintf("test-%d", nextRequest()), Type: typ, Target: target, Text: words})
	}
	call(alder, "take", "shoal-pebble", "")
	call(alder, "move", pupil.LocationID, "")
	call(thirdKey, "move", pupil.LocationID, "")
	for _, token := range []string{alder, birch, thirdKey} {
		for _, good := range []string{"wood", "fiber", "berries"} {
			call(token, "gather", good, "")
		}
	}
	piece := call(alder, "work_make", "lash", "柳湾浮篮").Target
	call(alder, "work_test", piece, "0")
	lesson := call(birch, "work_ask", piece, "").Target
	call(alder, "work_teach", lesson, "")
	letter := call(alder, "legacy_seal", pupil.ID+"/"+piece, "第一次试水是晴天。").Target
	recalled := call(alder, "legacy_seal", third.ID+"/shoal-pebble", "给你的石头").Target
	call(alder, "legacy_recall", recalled, "")
	call(alder, "legacy_words", "", "记得在柳湾见过的朋友。")
	// A long absence only projects critical vitals. Repeated reads and old
	// clients unaware of the warning must spend zero opportunities.
	now = now.Add(8 * time.Hour)
	for range 4 {
		_ = observe(t, s, alder, 0)
	}
	call(alder, "say", "", "回到河边。")
	critical := func() *VitalState { return observe(t, s, alder, 0).Survival.Bodies[0].Vital }
	notice := critical().Notice
	if notice == 0 || critical().Rounds != 0 {
		t.Fatal("missing fresh warning")
	}
	vwait := func(request string) Event {
		return act(t, s, alder, Action{Type: "vital_wait", RequestID: request, Notice: notice})
	}
	for i := 0; i < 5; i++ {
		now = now.Add(150 * time.Second)
		vwait(fmt.Sprintf("wait-%d", i))
	}
	vwait("wait-4")
	vwait("same-hour")
	if critical().Rounds != 5 {
		t.Fatal("same hour or retry spent a turn")
	}
	now = now.Add(150 * time.Second)
	call(birch, "vital_berries", teacher.ID, "")
	act(t, s, alder, Action{Type: "drink", RequestID: "sixth-rescue", Notice: notice})
	if critical() != nil {
		t.Fatal("last chance rescue must win")
	}
	now = now.Add(8 * time.Hour)
	notice = critical().Notice
	for i := 0; i < 6; i++ {
		vwait(fmt.Sprintf("last-%d", i))
		now = now.Add(150 * time.Second)
	}
	if v := critical(); v == nil || v.Status != "deceased" || v.Rounds != 6 {
		t.Fatalf("missing death: %+v", v)
	}
	if e := vwait("last-5"); e.Type != "vital_wait" {
		t.Fatal("lost final receipt")
	}
	_, err = s.Act(ctx, alder, Action{RequestID: "late", Type: "drink"})
	wantErrorCode(t, err, "deceased")
	err = s.CommandPet(ctx, alder, PetCommand{RequestID: "afterlife", Kind: "roam"})
	wantErrorCode(t, err, "deceased")
	near := observe(t, s, birch, 0)
	if slices.ContainsFunc(near.Nearby, func(r Resident) bool { return r.ID == teacher.ID }) {
		t.Fatal("deceased resident still present")
	}
	_, err = s.Act(ctx, thirdKey, Action{Type: "legacy_claim", Target: letter, RequestID: "wrong-recipient"})
	wantErrorCode(t, err, "conflict")
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = openWorldClock(path, 3600, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	claim := Action{Type: "legacy_claim", Target: letter, RequestID: "inherit"}
	first := act(t, s, birch, claim)
	if act(t, s, birch, claim) != first {
		t.Fatal("lost estate receipt")
	}
	if !slices.ContainsFunc(observe(t, s, birch, 0).Inventory, func(i Item) bool { return i.ID == piece }) {
		t.Fatal("wrong original")
	}
	copy := call(birch, "work_reproduce", lesson, "第二只浮篮").Target
	call(birch, "work_test", copy, "0")
	nextLesson := call(thirdKey, "work_ask", copy, "").Target
	call(birch, "work_teach", nextLesson, "")
	next := call(thirdKey, "work_reproduce", nextLesson, "第三只浮篮").Target
	hist, err := s.ItemHistory(ctx, next)
	if err != nil || len(hist.Lineage) != 3 || hist.Lineage[0].Maker.ID != teacher.ID || hist.Lineage[2].Teacher != pupil.Name {
		t.Fatalf("lineage %+v: %v", hist, err)
	}
	bio, err := s.Biography(ctx, teacher.ID)
	if err != nil || bio.Death == nil || bio.Meeting == nil || bio.Death.ID != critical().Death {
		t.Fatalf("biography %+v: %v", bio, err)
	}
	if !slices.ContainsFunc(bio.Events, func(e Event) bool { return e.Type == "vital_berries" && e.ActorID == pupil.ID }) {
		t.Fatal("rescuer missing from biography")
	}
	var unassigned string
	if err = s.reader.QueryRow("SELECT b.id FROM bequests b JOIN keepsake_cargo c ON c.package=b.id WHERE c.item='shoal-pebble' AND stage='ready'").Scan(&unassigned); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for _, key := range []string{birch, thirdKey} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			_, err := s.Act(ctx, key, Action{Type: "legacy_claim", Target: unassigned, RequestID: "pick-estate"})
			results <- err
		}(key)
	}
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		}
	}
	if winners != 1 {
		t.Fatal("estate must have exactly one owner")
	}
}

func TestVisitDeviceConsentDistanceAndDisconnect(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s, err := openWorldClock(filepath.Join(t.TempDir(), "door.db"), 3600, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a := join(t, s, alder)
	b := join(t, s, birch)
	device := func(owner, secret string) string {
		code, err := s.IssuePetPairing(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		key := strings.Repeat(secret, 64)
		if _, err = s.PairPet(ctx, key, code.Code); err != nil {
			t.Fatal(err)
		}
		return key
	}
	ad, bd, other := device(alder, "c"), device(birch, "d"), device(birch, "f")
	command := func(key, kind, target, words string) error {
		return s.CommandPet(ctx, key, PetCommand{RequestID: fmt.Sprintf("v-%d", nextRequest()), Kind: kind, Target: target, Text: words})
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	state := func(key string) PetState { v, err := s.PetState(ctx, key); must(err); return v }
	wantErrorCode(t, command(ad, "visit_knock", b.ID, ""), "conflict")
	act(t, s, alder, Action{Type: "take", Target: "shoal-pebble", RequestID: "stone"})
	act(t, s, alder, Action{Type: "move", Target: b.LocationID, RequestID: "meet"})
	act(t, s, alder, Action{Type: "move", Target: a.LocationID, RequestID: "leave"})
	wantErrorCode(t, command(alder, "visit_knock", b.ID, ""), "conflict")
	must(command(ad, "visit_knock", b.ID, ""))
	id := state(bd).Visit.ID
	wantErrorCode(t, command(ad, "visit_open", id, ""), "conflict")
	must(command(bd, "visit_open", id, ""))
	if state(other).Visit.Here {
		t.Fatal("two hosts have the guest")
	}
	wantErrorCode(t, command(other, "visit_greet", id, ""), "conflict")
	must(command(ad, "visit_show", id, "shoal-pebble"))
	if state(bd).Visit.ShownName != "卵石" {
		t.Fatal("show did not arrive")
	}
	wantErrorCode(t, command(ad, "visit_give", id, "shoal-pebble"), "conflict")
	act(t, s, alder, Action{Type: "move", Target: b.LocationID, RequestID: "arrive"})
	give := PetCommand{RequestID: "only-gift", Kind: "visit_give", Target: id, Text: "shoal-pebble"}
	must(s.CommandPet(ctx, ad, give))
	must(s.CommandPet(ctx, ad, give))
	if !slices.ContainsFunc(state(bd).Observation.Inventory, func(i Item) bool { return i.ID == "shoal-pebble" }) {
		t.Fatal("gift missing")
	}
	now = now.Add(50 * time.Second)
	must(s.PulseVisit(ctx, ad, id))
	must(s.PulseVisit(ctx, bd, id))
	now = now.Add(50 * time.Second)
	must(s.PulseVisit(ctx, ad, id))
	if state(bd).Visit == nil {
		t.Fatal("short disconnect lost visit")
	}
	now = now.Add(45 * time.Second)
	must(s.PulseVisit(ctx, bd, id))
	if state(ad).Visit != nil {
		t.Fatal("late heartbeat reopened visit")
	}
	must(command(ad, "visit_knock", b.ID, ""))
	next := state(bd).Visit.ID
	must(command(other, "visit_end", next, ""))
	if state(ad).Visit != nil {
		t.Fatal("declined visit still visible")
	}
	now = now.Add(8 * time.Hour)
	notice := state(ad).Observation.Survival.Bodies[0].Vital.Notice
	for i := range 6 {
		now = now.Add(150 * time.Second)
		if i == 5 {
			must(command(ad, "visit_knock", b.ID, ""))
			must(command(bd, "visit_open", state(bd).Visit.ID, ""))
		}
		act(t, s, alder, Action{Type: "vital_wait", RequestID: fmt.Sprintf("last-%d", i), Notice: notice})
	}
	if state(ad).Visit != nil || state(bd).Visit != nil {
		t.Fatal("death left a guest on the other desktop")
	}
}

func TestEstateRefusalPredeceasedHeirAndSurvivingShopkeeper(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s, err := openWorldClock(filepath.Join(t.TempDir(), "estate.db"), 3600, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := newRiverCompany(t, s)
	c.do(alder, "take", "shoal-pebble", "")
	c.do(alder, "move", "bend", "")
	c.do(c.customerToken, "move", "bend", "")
	c.do(birch, "take", "bend-twig", "")
	private := c.do(birch, "legacy_seal", c.buyer.ID+"/bend-twig", "给收件人的私信").Target
	orphan := c.do(alder, "legacy_seal", c.guest.ID+"/shoal-pebble", "给老朋友的私信").Target
	stall := c.do(alder, "shop_invite", c.guest.ID, "柳湾小铺").Target
	c.do(birch, "shop_accept", stall, "")
	c.do(alder, "gather", "berries", "")
	c.do(alder, "shop_stock", stall, "berries")
	order := c.do(c.customerToken, "shop_order", stall, "berries credit:wood").Target

	now = now.Add(8 * time.Hour)
	// Immediate care is still reachable while the desktop is roaming.
	if err = s.CommandPet(ctx, alder, PetCommand{Kind: "roam", RequestID: "roam"}); err != nil {
		t.Fatal(err)
	}
	v := observe(t, s, alder, 0).Survival.Bodies[0].Vital
	if _, err = s.PetLifeAction(ctx, alder, Action{Type: "drink", Notice: v.Notice, RequestID: "urgent-drink"}); err != nil {
		t.Fatal(err)
	}
	if err = s.CommandPet(ctx, alder, PetCommand{Kind: "stay", RequestID: "stay"}); err != nil {
		t.Fatal(err)
	}
	finish := func(key string) {
		t.Helper()
		for range 6 {
			v := observe(t, s, key, 0).Survival.Bodies[0].Vital
			if v.Status == "deceased" {
				return
			}
			now = now.Add(150 * time.Second)
			a := c.command("vital_wait", "", "")
			a.Notice = v.Notice
			act(t, s, key, a)
		}
		if observe(t, s, key, 0).Survival.Bodies[0].Vital.Status != "deceased" {
			t.Fatal("resident did not reach the end of this episode")
		}
	}
	finish(birch)
	c.do(alder, "shop_serve", order, "")
	if !c.owns(c.customerToken, "berries", 1) {
		t.Fatal("the surviving partner could not fulfill an existing order")
	}
	entry := func(key, id string) *LifeEntry {
		for _, item := range observe(t, s, key, 0).Life.Entries {
			if item.ID == id {
				return &item
			}
		}
		return nil
	}
	if e := entry(c.customerToken, private); e == nil || e.Kind != "inheritance" || !strings.Contains(e.Text, "柳湾") || !strings.Contains(e.Text, "给收件人的私信") {
		t.Fatal("recipient did not receive the location and letter")
	}
	c.do(c.customerToken, "legacy_decline", private, "")
	if e := entry(alder, private); e == nil || strings.Contains(e.Text, "私信") {
		t.Fatal("public estate leaked the private letter")
	}
	c.do(alder, "legacy_claim", private, "")
	finish(alder)
	c.do(c.customerToken, "legacy_claim", orphan, "")
	var phase string
	if err = s.reader.QueryRow("SELECT phase FROM river_pairs WHERE id=?", stall).Scan(&phase); err != nil || phase != "ended" {
		t.Fatalf("stall after both partners died: %s %v", phase, err)
	}
}

func TestDeathAndEstateBelongToOneTimeline(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	s, err := openWorldClock(filepath.Join(t.TempDir(), "branches.db"), 3600, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	join(t, s, alder)
	join(t, s, birch)
	act(t, s, alder, Action{Type: "take", Target: "shoal-pebble", RequestID: "stone"})
	now = now.Add(8 * time.Hour)
	timeline, err := s.CreateTimeline(ctx, alder, "fork")
	if err != nil {
		t.Fatal(err)
	}
	id := timeline.ID
	keys, err := s.ConsentTimeline(ctx, alder, id, "branch-a", timelineCursor(t, s, alder))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ConsentTimeline(ctx, birch, id, "branch-b", timelineCursor(t, s, birch)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.StartTimeline(ctx, alder, id); err != nil {
		t.Fatal(err)
	}
	lane := func(side, key string) Observation {
		t.Helper()
		o, err := s.ObserveTimeline(ctx, id, side, key, 0)
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	v := lane("a", keys.AToken).Survival.Bodies[0].Vital
	for i := range 6 {
		now = now.Add(150 * time.Second)
		_, err := s.ActTimeline(ctx, id, "a", keys.AToken, Action{Type: "vital_wait", RequestID: fmt.Sprintf("tick-%d", i), Notice: v.Notice})
		if err != nil {
			t.Fatal(err)
		}
	}
	dead := lane("a", keys.AToken)
	if dead.Survival.Bodies[0].Vital.Status != "deceased" || len(dead.Inventory) != 0 {
		t.Fatal("branch A should archive the resident and seal the estate")
	}
	for _, o := range []Observation{observe(t, s, alder, 0), lane("b", keys.BToken)} {
		if o.Survival.Bodies[0].Vital.Rounds != 0 || len(o.Inventory) != 1 || o.Inventory[0].ID != "shoal-pebble" {
			t.Fatal("another timeline spent this life or lost its object")
		}
	}
}
