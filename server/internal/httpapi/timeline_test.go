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

func TestTimelineParticipationHTTP(t *testing.T) {
	ctx := context.Background()
	s, err := world.Open(filepath.Join(t.TempDir(), "river.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	token := strings.Repeat("a", 64)
	on, err := s.Onboard(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Join(ctx, token, on.Names[0]); err != nil {
		t.Fatal(err)
	}
	h := New(s)
	call := func(method, path, key, body string, want int) []byte {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if key != "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: want %d, got %d %s", method, path, want, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	var t0 world.Timeline
	raw := call("POST", "/api/timelines/create", token, `{"request_id":"river-fork"}`, 200)
	if err = json.Unmarshal(raw, &t0); err != nil {
		t.Fatal(err)
	}
	base := "/api/timelines/" + t0.ID
	call("PUT", base+"/consent", token, "{}", 400)
	call("PUT", base+"/consent", token, `{"checkpoint":"test"}`, 400)
	call("PUT", base+"/consent", token, `{"checkpoint":"test","observed_cursor":999}`, 400)
	o, err := s.Observe(ctx, token, 0)
	if err != nil {
		t.Fatal(err)
	}
	const mark = "private-checkpoint-for-test"
	var keys world.TimelineConsent
	raw = call("PUT", base+"/consent", token, fmt.Sprintf(`{"checkpoint":"%s","observed_cursor":%d}`, mark, o.Survival.Cursor), 200)
	if err = json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	call("POST", base+"/start", token, "{}", 200)
	call("GET", base+"/a/observe", token, "", 401)
	call("GET", "/api/observe", keys.AToken, "", 401)
	call("GET", base+"/a/observe", keys.BToken, "", 401)
	call("GET", base+"/a/observe", keys.AToken, "", 200)
	call("POST", base+"/a/actions", keys.AToken, `{"request_id":"stroll","type":"move","target":"bend"}`, 200)
	call("GET", base+"/b/events?after=0", "", "", 200)
	call("GET", "/api/timelines/missing", "", "", 404)
	var c world.TimelineComparison
	raw = call("GET", base, "", "", 200)
	if err = json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	if c.A.EventCount != 1 || c.B.EventCount != 0 || c.A.Residents[0].LocationID == c.B.Residents[0].LocationID {
		t.Fatalf("comparison: %+v", c)
	}
	for _, secret := range []string{mark, token, keys.AToken, keys.BToken} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("private enrollment data exposed in comparison")
		}
	}
}
