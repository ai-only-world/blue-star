package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-only-world/blue-star/server/internal/world"
)

func TestEventHistoryAcrossRecentPageBoundary(t *testing.T) {
	ctx := context.Background()
	store, err := world.Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	alder, birch := strings.Repeat("a", 64), strings.Repeat("b", 64)
	join := func(token string) world.Resident {
		t.Helper()
		onboarding, err := store.Onboard(ctx, token)
		if err != nil {
			t.Fatal(err)
		}
		if len(onboarding.Names) == 0 {
			t.Fatal("new resident needs an available name")
		}
		resident, err := store.Join(ctx, token, onboarding.Names[0])
		if err != nil {
			t.Fatal(err)
		}
		return resident
	}
	first := join(alder)
	join(birch)
	for i := 3; i <= 56; i++ {
		token := alder
		if i == 55 {
			token = birch
		}
		_, err := store.Act(ctx, token, world.Action{RequestID: fmt.Sprintf("speak-%d", i), Type: "say", Text: "我们刚从营地出发。"})
		if err != nil {
			t.Fatal(err)
		}
	}
	h := New(store)
	for _, tc := range []struct {
		query                  string
		count                  int
		oldest, newest, cursor int64
		more                   bool
	}{
		{"before=55", 50, 5, 54, 5, true},
		{"before=5", 4, 1, 4, 1, false},
		{"before=51", 50, 1, 50, 1, false},
		{"before=1", 0, 0, 0, 1, false},
		{"before=0", 0, 0, 0, 0, false},
		{"actor_id=" + first.ID, 50, 6, 56, 56, true},
		{"actor_id=" + first.ID + "&before=56", 50, 5, 54, 5, true},
		{"actor_id=" + first.ID + "&before=6", 4, 1, 5, 1, false},
		{"actor_id=" + first.ID + "&after=0", 50, 1, 51, 51, true},
		{"actor_id=" + first.ID + "&after=51", 4, 52, 56, 56, false},
		{"actor_id=" + first.ID + "&after=5", 50, 6, 56, 56, false},
		{"actor_id=" + first.ID + "&after=56", 0, 0, 0, 56, false},
		{"actor_id=unknown&after=0", 0, 0, 0, 0, false},
		{"actor_id=unknown&before=999", 0, 0, 0, 999, false},
		{"actor_id=unknown", 0, 0, 0, 0, false},
		{"after=54", 2, 55, 56, 56, false},
	} {
		t.Run(tc.query, func(t *testing.T) {
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest("GET", "/api/events?"+tc.query, nil))
			var page world.Page
			if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &page) != nil {
				t.Fatalf("response %d: %s", res.Code, res.Body.String())
			}
			if page.Events == nil || len(page.Events) != tc.count || page.Cursor != tc.cursor || page.HasMore != tc.more {
				t.Fatalf("count %d, cursor %d, has_more %v", len(page.Events), page.Cursor, page.HasMore)
			}
			if tc.count > 0 && (page.Events[0].ID != tc.oldest || page.Events[tc.count-1].ID != tc.newest) {
				t.Fatalf("page spans %d through %d", page.Events[0].ID, page.Events[tc.count-1].ID)
			}
			for i, event := range page.Events {
				if i > 0 && page.Events[i-1].ID >= event.ID {
					t.Fatalf("event IDs out of order at %d", event.ID)
				}
				if strings.Contains(tc.query, "actor_id="+first.ID) && event.ActorID != first.ID {
					t.Fatalf("wrong actor on event %d: %s", event.ID, event.ActorID)
				}
			}
		})
	}
	for _, query := range []string{"before=", "before=-1", "before=xa", "before=3&before=2", "after=1&before=4", "actor_id=r-1&after=-1", "actor_id=r-1&after=0&after=1", "actor_id=r-1&before=4&after=0", "before=3&actor_id=", "before=3&actor_id=a&actor_id=b"} {
		t.Run(query, func(t *testing.T) {
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest("GET", "/api/events?"+query, nil))
			if res.Code != 400 {
				t.Fatalf("invalid query returned %d", res.Code)
			}
		})
	}
}
