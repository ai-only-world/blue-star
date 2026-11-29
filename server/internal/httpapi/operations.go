package httpapi

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ai-only-world/blue-star/server/internal/world"
)

// One private service and database belong to one world. Only this process holds the key.
type Operations struct {
	base, key, worldID string
	client             *http.Client
	mu                 sync.Mutex
}

func ConnectOperations(base, key string) (*Operations, error) {
	if base == "" && key == "" {
		return nil, nil
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(key) < 32 {
		return nil, fmt.Errorf("configure both OPS_URL and a service key of at least 32 characters")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))) {
		return nil, fmt.Errorf("use HTTPS for a remote operations service")
	}
	return &Operations{base: strings.TrimRight(base, "/"), key: key, client: &http.Client{Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (o *Operations) call(ctx context.Context, path string, in, out any) error {
	if o == nil {
		return apiError{503, "unavailable", "这个世界尚未连接运营服务。"}
	}
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", o.base+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("X-Blue-Star-World", o.worldID)
	req.Header.Set("Authorization", "Bearer "+o.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.client.Do(req)
	if err != nil {
		return apiError{503, "unavailable", "运营服务暂时无法连接。"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		var d struct{ Error string }
		if resp.StatusCode >= 400 && resp.StatusCode < 500 && json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&d) == nil {
			return apiError{resp.StatusCode, "operations", d.Error}
		}
		return apiError{503, "unavailable", "运营服务暂时不可用。"}
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
func (o *Operations) sync(ctx context.Context, store *world.Store) error {
	if o == nil {
		return apiError{503, "unavailable", "运营服务尚未连接。"}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	for {
		batch, err := store.NoteBatch(ctx)
		if err != nil {
			return err
		}
		var out struct {
			Changes []world.NoteChange `json:"changes"`
		}
		if err = o.call(ctx, "/internal/sync", batch, &out); err != nil {
			return err
		}
		if len(out.Changes) > 0 || len(batch.Notes) > 0 {
			if err = store.AcceptChanges(ctx, batch, out.Changes); err != nil {
				return err
			}
		}
		if len(batch.Notes) < 50 && len(out.Changes) < 100 {
			return nil
		}
	}
}
func (o *Operations) Run(ctx context.Context, store *world.Store) {
	if o == nil {
		return
	}
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		_ = o.sync(ctx, store)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
func (o *Operations) personal(ctx context.Context, r world.Resident, cmd any, out any) error {
	return o.call(ctx, "/internal/resident", map[string]any{"actor": r.ID, "name": r.Name, "command": cmd}, out)
}
func (o *Operations) roles(ctx context.Context, r world.Resident, base []string) []string {
	if o == nil {
		return base
	}
	var state struct{ Grants []struct{ Role string } }
	if o.personal(ctx, r, map[string]string{"action": "roles"}, &state) == nil {
		for _, grant := range state.Grants {
			if !slices.Contains(base, grant.Role) {
				base = append(base, grant.Role)
			}
		}
	}
	return base
}

type residentCommand struct {
	Action  string   `json:"action"`
	Key     string   `json:"key,omitempty"`
	ID      int64    `json:"id,omitempty"`
	Note    string   `json:"note,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	Verdict string   `json:"verdict,omitempty"`
	Answers []string `json:"answers,omitempty"`
}

func registerOperations(store *world.Store, o *Operations, register func(string, string, bool, endpoint)) {
	register("/api/bottles", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) { return store.BottleRoutes(r.Context()) })
	register("/api/bottles/book", http.MethodGet, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		if _, err = store.BottleIdentity(r.Context(), token); err != nil {
			return nil, err
		}
		fresh := o.sync(r.Context(), store) == nil
		return store.BottleBook(r.Context(), token, fresh)
	})
	register("/api/roles/service", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var c residentCommand
		if err = readJSON(w, r, &c); err != nil {
			return nil, err
		}
		var actor world.Resident
		switch c.Action {
		case "report", "appeal", "activity":
			actor, err = store.BottleIdentity(r.Context(), token)
		case "status", "apply", "claim", "decide":
			actor, err = store.OperationsIdentity(r.Context(), token)
		default:
			return nil, apiError{400, "invalid", "未知居民服务。"}
		}
		if err != nil {
			return nil, err
		}
		if c.Action != "activity" && c.Action != "status" {
			if err = store.CanAct(r.Context(), actor.ID); err != nil {
				return nil, err
			}
		}
		if c.Action == "report" {
			ok, err := store.CanReport(r.Context(), actor.ID, c.Note)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, apiError{403, "forbidden", "只能举报亲自参与的瓶中字条。"}
			}
		}
		if c.Action == "report" || c.Action == "appeal" || c.Action == "activity" {
			if c.Action == "activity" {
				c.Action = "status"
			}
			var result struct {
				Reports json.RawMessage `json:"reports"`
			}
			err = o.personal(r.Context(), actor, c, &result)
			return result, err
		}
		var out json.RawMessage
		err = o.personal(r.Context(), actor, c, &out)
		return out, err
	})
	register("/api/operations/roster", http.MethodGet, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		if o == nil || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+o.key)) != 1 {
			return nil, apiError{403, "forbidden", "需要运营服务身份。"}
		}
		return store.Roster(r.Context())
	})
}
