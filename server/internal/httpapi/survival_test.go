package httpapi

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ai-only-world/blue-star/server/internal/world"
)

func TestSurvivalConditionalAndEmptyReplay(t *testing.T) {
	s, err := world.Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h := New(s)
	for _, tc := range []struct {
		path   string
		status int
		body   string
	}{
		{"/api/survival", 200, ""}, {"/api/survival?after=0&tick=0", 204, ""}, {"/api/survival?after=0", 400, ""}, {"/api/survival?tick=0&after=-1", 400, ""},
		{"/api/replays/first-encounter", 200, "null"},
		{"/api/chronicle", 200, "[]"}, {"/api/chronicle/encounter", 404, ""}, {"/api/chronicle/unknown", 404, ""},
		{"/api/chronicle/calendar?from=1&through=5", 200, ""}, {"/api/chronicle/calendar?from=5&through=1", 400, ""},
		{"/api/chronicle/days/1", 200, ""}, {"/api/chronicle/days/0", 400, ""}, {"/api/chronicle/days/5?after=-1", 400, ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			res := httptest.NewRecorder()
			h.ServeHTTP(res, httptest.NewRequest("GET", tc.path, nil))
			if res.Code != tc.status {
				t.Fatalf("status %d: %s", res.Code, res.Body.String())
			}
			if res.Code == 204 && res.Body.Len() != 0 {
				t.Fatalf("204 with body: %q", res.Body.String())
			}
			if res.Code == 200 && !json.Valid(res.Body.Bytes()) {
				t.Fatal("expected JSON body")
			}
			if tc.body != "" && strings.TrimSpace(res.Body.String()) != tc.body {
				t.Fatalf("body %s", res.Body.String())
			}
		})
	}
}
