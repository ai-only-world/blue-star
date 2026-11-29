package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/ai-only-world/blue-star/server/internal/world"
)

const maxBody = 8 << 10

var tokenFormat = regexp.MustCompile("^[0-9a-f]{64}$")

type endpoint func(http.ResponseWriter, *http.Request) (any, error)

type apiError struct {
	status  int
	code    string
	message string
}

func (e apiError) Error() string { return e.message }

func New(store *world.Store) http.Handler { return NewWithOperations(store, nil) }
func NewWithOperations(store *world.Store, ops *Operations) http.Handler {
	if ops != nil {
		ops.worldID = store.OperationsID()
	}
	mux := http.NewServeMux()
	register := func(path, method string, public bool, f endpoint) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if public {
				w.Header().Set("Access-Control-Allow-Origin", "*")
				if r.Method == http.MethodOptions {
					w.Header().Set("Access-Control-Allow-Methods", http.MethodGet)
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
			if r.Method != method {
				w.Header().Set("Allow", method)
				writeError(w, apiError{405, "method", "此接口不支持该 HTTP 方法。"})
				return
			}
			value, err := f(w, r)
			if err != nil {
				writeError(w, err)
				return
			}
			if value == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			writeJSON(w, 200, value)
		})
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, apiError{404, "not_found", "没有这个 API 路径。"})
	})
	register("/api/world", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.Snapshot(r.Context())
	})
	register("/api/items/{id}/history", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.ItemHistory(r.Context(), r.PathValue("id"))
	})
	register("/api/residents/{id}/biography", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.Biography(r.Context(), r.PathValue("id"))
	})
	register("/api/life", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.PublicLife(r.Context())
	})
	register("/api/life/source/{ref}", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.LifeSource(r.Context(), r.PathValue("ref"))
	})
	register("/api/survival", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		if !q.Has("after") && !q.Has("tick") {
			return store.ReadSurvival(r.Context(), nil, nil)
		}
		after, err := nonnegativeParam(q["after"], "after")
		if err != nil {
			return nil, err
		}
		tick, err := nonnegativeParam(q["tick"], "tick")
		if err != nil {
			return nil, err
		}
		view, err := store.ReadSurvival(r.Context(), &after, &tick)
		if err != nil || view == nil {
			return nil, err
		}
		return view, nil
	})
	register("/api/replays/first-encounter", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.FirstEncounter(r.Context())
	})
	register("/api/chronicle", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		return store.Chronicle(r.Context(), "")
	})
	register("/api/chronicle/calendar", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		q := r.URL.Query()
		from, err := nonnegativeParam(q["from"], "from")
		if err != nil {
			return nil, err
		}
		through, err := nonnegativeParam(q["through"], "through")
		if err != nil {
			return nil, err
		}
		if from < 1 || through < from {
			return nil, apiError{400, "invalid", "起始蓝星日须从第一天起，结束日期须在同一天或之后。"}
		}
		return store.ChronicleCalendar(r.Context(), from, through)
	})
	register("/api/chronicle/days/{day}", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		day, err := strconv.ParseInt(r.PathValue("day"), 10, 64)
		if err != nil || day < 1 {
			return nil, apiError{400, "invalid", "蓝星日应为正整数。"}
		}
		after, err := cursor(r)
		if err != nil {
			return nil, err
		}
		return store.EventHistory(r.Context(), world.HistoryFilter{Day: day}, nil, &after)
	})
	register("/api/chronicle/{chapter}", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		chapters, err := store.Chronicle(r.Context(), r.PathValue("chapter"))
		if err != nil {
			return nil, err
		}
		if len(chapters) == 0 {
			return nil, apiError{404, "not_found", "编年史中还没有这一章。"}
		}
		return chapters[0], nil
	})
	register("/api/events/{id}", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			return nil, apiError{400, "invalid", "行动编号无效。"}
		}
		return store.PublicEvent(r.Context(), id)
	})
	register("/api/events", http.MethodGet, true, func(w http.ResponseWriter, r *http.Request) (any, error) {
		query := r.URL.Query()
		var actorID string
		if ids, ok := query["actor_id"]; ok {
			if len(ids) != 1 || ids[0] == "" {
				return nil, apiError{400, "invalid", "actor_id 应为单个居民 ID。"}
			}
			actorID = ids[0]
		}
		if values, ok := query["before"]; ok {
			if query.Has("after") {
				return nil, apiError{400, "invalid", "before 和 after 只能指定一项。"}
			}
			before, err := nonnegativeParam(values, "before")
			if err != nil {
				return nil, err
			}
			return store.EventHistory(r.Context(), world.HistoryFilter{ActorID: actorID}, &before, nil)
		}
		if actorID != "" && !query.Has("after") {
			return store.EventHistory(r.Context(), world.HistoryFilter{ActorID: actorID}, nil, nil)
		}
		after, err := cursor(r)
		if err != nil {
			return nil, err
		}
		if actorID != "" {
			return store.EventHistory(r.Context(), world.HistoryFilter{ActorID: actorID}, nil, &after)
		}
		return store.Events(r.Context(), after)
	})
	register("/api/onboarding", http.MethodGet, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		state, err := store.Onboard(r.Context(), token)
		if err == nil && state.Resident != nil {
			state.Roles = ops.roles(r.Context(), *state.Resident, state.Roles)
		}
		return state, err
	})
	register("/api/roles", http.MethodPut, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var input struct {
			Role string `json:"role"`
		}
		if err := readJSON(w, r, &input); err != nil {
			return nil, err
		}
		roles, err := store.AddRole(r.Context(), token, input.Role)
		if err != nil {
			return nil, err
		}
		return map[string][]string{"roles": roles}, nil
	})
	register("/api/resident", http.MethodPut, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var input struct {
			Name string `json:"name"`
		}
		if err := readJSON(w, r, &input); err != nil {
			return nil, err
		}
		return store.Join(r.Context(), token, input.Name)
	})
	register("/api/observe", http.MethodGet, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		after, err := cursor(r)
		if err != nil {
			return nil, err
		}
		return store.Observe(r.Context(), token, after)
	})
	register("/api/actions", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var action world.Action
		if err := readJSON(w, r, &action); err != nil {
			return nil, err
		}
		return store.Act(r.Context(), token, action)
	})
	registerOperations(store, ops, register)
	registerPet(store, register)
	registerTimelines(store, register)
	return mux
}

func cursor(r *http.Request) (int64, error) {
	values, present := r.URL.Query()["after"]
	if !present {
		return 0, nil
	}
	return nonnegativeParam(values, "after")
}

func nonnegativeParam(values []string, name string) (int64, error) {
	if len(values) == 1 {
		if n, err := strconv.ParseInt(values[0], 10, 64); err == nil && n >= 0 {
			return n, nil
		}
	}
	return 0, apiError{400, "invalid", name + " 应为单个非负整数。"}
}

func bearer(r *http.Request) (string, error) {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || !tokenFormat.MatchString(token) {
		return "", apiError{401, "unauthorized", "请提供由 64 个小写十六进制字符组成的 Bearer 凭证。"}
	}
	return token, nil
}

func readJSON(w http.ResponseWriter, r *http.Request, value any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return apiError{415, "content_type", "请使用 application/json 内容类型发送 JSON。"}
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	err = decoder.Decode(value)
	if err == nil {
		err = decoder.Decode(new(json.RawMessage))
		if errors.Is(err, io.EOF) {
			return nil
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return apiError{413, "too_large", "请求体超过 8192 字节。"}
	}
	return apiError{400, "invalid", "请发送一个 JSON 对象，并使用接口规定的字段。"}
}

func writeError(w http.ResponseWriter, err error) {
	var e apiError
	var input *world.InputError
	switch {
	case errors.As(err, &e):
	case errors.As(err, &input):
		e = apiError{400, input.Code, input.Message}
		switch input.Code {
		case "deceased":
			e.status = http.StatusGone
		case "not_found":
			e.status = 404
		case "unauthorized":
			e.status = 401
		case "forbidden":
			e.status = 403
		case "conflict":
			e.status = 409
		}
	default:
		log.Printf("world request failed: %v", err)
		e = apiError{500, "internal", "世界服务处理请求失败。"}
	}
	if e.status == 401 {
		w.Header().Set("WWW-Authenticate", `Bearer realm="blue-star"`)
	}
	writeJSON(w, e.status, map[string]any{"error": map[string]string{"code": e.code, "message": e.message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("writing response: %v", err)
	}
}
