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

// All contracts go through Act and Observe, the same boundaries as a resident runner.
type riverCompany struct {
	t                  *testing.T
	s                  *Store
	i                  int
	host, guest, buyer Resident
	customerToken      string
}

func newRiverCompany(t *testing.T, s *Store) *riverCompany {
	t.Helper()
	c := &riverCompany{t: t, s: s, customerToken: strings.Repeat("c", 64)}
	c.host = join(t, s, alder)
	c.guest = join(t, s, birch)
	c.buyer = join(t, s, c.customerToken)
	return c
}
func (c *riverCompany) command(kind, target, text string) Action {
	c.i++
	return Action{RequestID: fmt.Sprintf("river-%d", c.i), Type: kind, Target: target, Text: text}
}
func (c *riverCompany) do(token, kind, target, text string) Event {
	c.t.Helper()
	return act(c.t, c.s, token, c.command(kind, target, text))
}
func (c *riverCompany) fails(token, kind, target, text, code string) {
	c.t.Helper()
	_, err := c.s.Act(context.Background(), token, c.command(kind, target, text))
	wantErrorCode(c.t, err, code)
}
func (c *riverCompany) offered(token, kind, target string) bool {
	c.t.Helper()
	return slices.ContainsFunc(observe(c.t, c.s, token, 0).Life.Choices, func(o LifeChoice) bool { return o.Type == kind && o.Target == target })
}
func (c *riverCompany) owns(token, good string, n int) bool {
	c.t.Helper()
	return observe(c.t, c.s, token, 0).Survival.Packs[0].Goods[good] == n
}

func TestRiverStallLastPortionCreditAndBarter(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "store.db"))
	defer s.Close()
	c := newRiverCompany(t, s)
	c.fails(alder, "shop_invite", c.guest.ID, "渡口小铺", "conflict")
	c.do(alder, "move", c.guest.LocationID, "")
	invite := c.do(alder, "shop_invite", c.guest.ID, "渡口小铺")
	c.fails(alder, "shop_accept", invite.Target, "", "conflict")
	c.fails(c.customerToken, "shop_accept", invite.Target, "", "conflict")
	c.do(birch, "shop_decline", invite.Target, "")
	c.fails(birch, "shop_accept", invite.Target, "", "conflict")
	stall := c.do(alder, "shop_invite", c.guest.ID, "渡口小铺").Target
	c.do(birch, "shop_accept", stall, "")
	c.do(alder, "gather", "berries", "")
	c.do(alder, "shop_stock", stall, "berries")
	c.do(c.customerToken, "move", "bend", "")
	c.do(c.customerToken, "take", "bend-twig", "")
	c.fails(c.customerToken, "shop_collect", stall, "berries", "conflict")
	offer := c.do(c.customerToken, "shop_order", stall, "berries bend-twig").Target
	c.do(c.customerToken, "drop", "bend-twig", "")
	c.fails(birch, "shop_serve", offer, "", "conflict") // Inventory changed since the bid.
	if !c.owns(c.customerToken, "berries", 0) {
		t.Fatal("a failed payment delivered goods")
	}
	c.do(c.customerToken, "take", "bend-twig", "")
	c.fails(alder, "shop_serve", offer, "", "conflict")
	cmd := c.command("shop_serve", offer, "")
	receipt := act(t, s, birch, cmd)
	if receipt.Target != "bend-twig" || receipt.ItemName != "柳枝" || act(t, s, birch, cmd) != receipt {
		t.Fatal("missing or duplicated unique payment", receipt)
	}
	bag := observe(t, s, birch, 0).Inventory
	if !slices.ContainsFunc(bag, func(item Item) bool { return item.ID == "bend-twig" }) || !c.owns(c.customerToken, "berries", 1) {
		t.Fatalf("goods did not move to the agreed recipients: %v", bag)
	}
	c.do(alder, "gather", "berries", "")
	c.do(alder, "shop_stock", stall, "berries")
	debt := c.do(c.customerToken, "shop_order", stall, "berries credit:wood").Target
	c.do(birch, "shop_serve", debt, "")
	c.fails(c.customerToken, "shop_repay", debt, "", "conflict")
	c.do(c.customerToken, "move", "reeds", "")
	self := observe(t, s, c.customerToken, 0).Life
	if !slices.ContainsFunc(self.Entries, func(e LifeEntry) bool { return e.ID == debt && strings.Contains(e.Text, "还欠") }) {
		t.Fatal("lost the bill after leaving the shop")
	}
	c.do(c.customerToken, "gather", "wood", "")
	c.fails(c.customerToken, "shop_repay", debt, "", "conflict")
	c.do(c.customerToken, "move", "bend", "")
	c.do(c.customerToken, "shop_repay", debt, "")
	c.fails(c.customerToken, "shop_repay", debt, "", "conflict")
	c.do(alder, "shop_collect", stall, "wood")
	if !c.owns(alder, "wood", 1) || !c.owns(c.customerToken, "wood", 0) {
		t.Fatal("settled credit did not enter the shared till")
	}
}

func TestRiverJourneyUsesActualTravelAndConsent(t *testing.T) {
	s := openWorld(t, filepath.Join(t.TempDir(), "trip.db"))
	defer s.Close()
	c := newRiverCompany(t, s)
	c.do(alder, "move", "bend", "")
	c.fails(alder, "trip_invite", c.guest.ID, "mouth", "invalid")
	trip := c.do(alder, "trip_invite", c.guest.ID, "reeds").Target
	c.do(birch, "trip_accept", trip, "")
	c.fails(c.customerToken, "trip_leave", trip, "", "conflict")
	c.do(birch, "trip_reroute", trip, "shoal")
	c.fails(birch, "trip_agree", trip, "", "conflict")
	c.do(alder, "trip_agree", trip, "")
	if !c.offered(alder, "move", "shoal") {
		t.Fatal("resident cannot see the next step")
	}
	c.do(alder, "move", "shoal", "")
	c.fails(alder, "trip_arrive", trip, "", "conflict")
	c.do(alder, "trip_wait", trip, "")
	c.do(birch, "move", "shoal", "")
	if !c.offered(birch, "trip_arrive", trip) {
		t.Fatal("arrival missing after both companions walked to the agreed reach")
	}
	c.do(birch, "trip_arrive", trip, "")
	c.fails(alder, "trip_arrive", trip, "", "conflict")
	next := c.do(birch, "trip_invite", c.host.ID, "spring").Target
	c.do(alder, "trip_accept", next, "")
	c.do(birch, "trip_leave", next, "")
	c.fails(alder, "trip_wait", next, "", "conflict")
}

func TestRiverShiftPrivateInstructionsAndFollowingDay(t *testing.T) {
	now := time.Unix(1800000000, 0)
	s, err := openWorldClock(filepath.Join(t.TempDir(), "shifts.db"), 24, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c := newRiverCompany(t, s)
	c.do(alder, "move", "bend", "")
	duty := "早上给柳湾的朋友送些纤维。"
	shift := c.do(alder, "swapday_invite", c.guest.ID, duty).Target
	c.do(birch, "swapday_accept", shift, "去浅滩给我捡一枚石子。")
	if !slices.ContainsFunc(observe(t, s, birch, 0).Life.Entries, func(e LifeEntry) bool { return e.ID == shift && strings.Contains(e.Text, duty) }) {
		t.Fatal("missing duty at handover")
	}
	c.do(birch, "gather", "fiber", "")
	c.do(birch, "give", c.host.ID, "fiber")
	c.fails(birch, "swapday_report", shift, "两件差事完成了。", "conflict")
	now = now.Add(24 * time.Second)
	if !c.offered(birch, "swapday_report", shift) {
		t.Fatal("report missing after the day changed")
	}
	c.fails(c.customerToken, "swapday_report", shift, "代写", "conflict")
	report := c.do(birch, "swapday_report", shift, "已经亲手把纤维交给他。")
	if !strings.Contains(report.Text, "2 条行动") {
		t.Fatalf("report failed to use actual history: %v", report)
	}
	c.fails(birch, "swapday_report", shift, "这份重复", "conflict")
	c.do(alder, "swapday_report", shift, "我没找到石子，明天再去。")
	public, err := s.PublicLife(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range public.Entries {
		if strings.Contains(row.Text, duty) || strings.Contains(row.Text, "没找到石子") {
			t.Fatal("private handover leaked into public activity", row)
		}
	}
}

func TestRiverShiftLoadsEarlySave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "early-shifts.db")
	now := time.Unix(1800000000, 0)
	open := func() *Store {
		t.Helper()
		s, err := openWorldClock(path, 24, func() time.Time { return now })
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	c := newRiverCompany(t, s)
	c.do(alder, "move", "bend", "")
	shift := c.do(alder, "swapday_invite", c.guest.ID, "替我备粮。").Target
	c.do(birch, "swapday_accept", shift, "替我去柳湾看看。")
	c.do(birch, "gather", "berries", "")
	// The first shift schema only recorded the starting day and event cursor.
	if _, err := s.writer.Exec("ALTER TABLE river_swaps DROP COLUMN report_day; ALTER TABLE river_swaps DROP COLUMN end_cursor;"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	c.s = open()
	defer c.s.Close()
	if c.offered(birch, "swapday_report", shift) {
		t.Fatal("shift ended during the same-day upgrade")
	}
	now = now.Add(24 * time.Second)
	if !c.offered(birch, "swapday_report", shift) {
		t.Fatal("upgraded shift lacked a handover deadline")
	}
	report := c.do(birch, "swapday_report", shift, "备好了。")
	if !strings.Contains(report.Text, "1 条行动") {
		t.Fatalf("lost original shift activity: %+v", report)
	}
}
