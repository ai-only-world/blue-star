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

func TestHourlyCalendarPreservesResidentCommitments(t *testing.T) {
	for _, oldRate := range []int64{180, 1000} {
		t.Run(fmt.Sprint(oldRate), func(t *testing.T) {
			start := time.Unix(1800000000, 0)
			now := start
			path := filepath.Join(t.TempDir(), "river.db")
			open := func(day int64) *Store {
				t.Helper()
				s, err := openWorldClock(path, day, func() time.Time { return now })
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			s := open(oldRate)
			defer func() { s.Close() }()
			c := newRiverCompany(t, s)
			c.do(birch, "move", c.host.LocationID, "")
			c.do(alder, "take", "shoal-pebble", "")
			c.do(alder, "take", "shoal-branch", "")
			early := c.do(alder, "letter_seal", "shoal-pebble", "1｜读石纹｜那日遇见同伴。").Target
			later := c.do(alder, "letter_seal", "shoal-branch", "5｜数年轮｜等候新枝。").Target
			trip := c.do(alder, "trip_invite", c.guest.ID, "bend").Target
			c.do(birch, "trip_accept", trip, "")
			c.do(alder, "trip_wait", trip, "")
			first := c.do(alder, "swapday_invite", c.guest.ID, "看看石滩。").Target
			c.do(birch, "swapday_accept", first, "留下柳湾的消息。")
			c.do(birch, "say", "", "交接日的一条行动。")
			now = start.Add(time.Duration(oldRate*2+1) * time.Second) // Old day three, new day one.
			c.do(birch, "say", "", "这条在交班之后。")
			current := c.do(alder, "swapday_invite", c.guest.ID, "留意下游。").Target
			c.do(birch, "swapday_accept", current, "帮我守店。")

			for range 2 { // Opening the new calendar a second time has no effect.
				if err := s.Close(); err != nil {
					t.Fatal(err)
				}
				s = open(DefaultDaySeconds)
				c.s = s
				if !c.offered(birch, "letter_interpret", early) || c.offered(birch, "letter_interpret", later) {
					t.Fatal("clock adoption changed the maturity of a sealed letter")
				}
				if !c.offered(alder, "trip_wait", trip) {
					t.Fatal("an expired day's meeting promise appeared active again")
				}
				if !c.offered(birch, "swapday_report", first) || c.offered(birch, "swapday_report", current) {
					t.Fatal("two old-clock shifts were merged into one working day")
				}
			}
			report := c.do(birch, "swapday_report", first, "把当天的见闻交给你。")
			if !strings.Contains(report.Text, "1 条行动") || !strings.Contains(report.Text, "第 1 天") {
				t.Fatalf("shift gained evidence from a later day or an invalid start date: %s", report.Text)
			}
			now = start.Add(time.Hour)
			if !c.offered(birch, "swapday_report", current) || c.offered(birch, "letter_interpret", later) {
				t.Fatal("current shift should mature on new day two")
			}
			now = start.Add(3*time.Hour - time.Millisecond)
			if c.offered(birch, "letter_interpret", later) {
				t.Fatal("three remaining world days were shortened")
			}
			now = start.Add(3 * time.Hour)
			c.do(birch, "letter_interpret", later, "这是沿河相等的年轮。")
		})
	}
}

func TestHourlyCalendarDatesWorksByTheirReceipts(t *testing.T) {
	start := time.Unix(1800000000, 0)
	now := start
	path := filepath.Join(t.TempDir(), "river.db")
	s, err := openWorldClock(path, 1000, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	c := newRiverCompany(t, s)
	c.do(alder, "gather", "wood", "")
	c.do(alder, "gather", "fiber", "")
	c.do(birch, "move", c.host.LocationID, "")
	now = start.Add(3600 * time.Second)
	// Old day four began 600 seconds earlier, on new day one.
	piece := c.do(alder, "work_make", "lash", "清涟").Target
	lesson := c.do(birch, "work_ask", piece, "").Target
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = openWorldClock(path, DefaultDaySeconds, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	view, err := s.PublicLife(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{piece, lesson} {
		if !slices.ContainsFunc(view.Entries, func(e LifeEntry) bool { return e.ID == id && e.Day == 2 }) {
			t.Fatalf("could not find day-two object %s: %+v", id, view.Entries)
		}
	}
}

func TestHourlyCalendarOpensSaveWithoutLifeTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.db")
	s, err := OpenWithDaySeconds(path, 180)
	if err != nil {
		t.Fatal(err)
	}
	join(t, s, alder)
	if _, err = s.writer.Exec("DROP TABLE future_letters; DROP TABLE river_swaps; DROP TABLE work_lessons;"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if observe(t, s, alder, 0).Survival.Clock.DaySeconds != DefaultDaySeconds {
		t.Fatal("old save did not adopt the new day length")
	}
}
