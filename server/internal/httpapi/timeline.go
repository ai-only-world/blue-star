package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/ai-only-world/blue-star/server/internal/world"
)

func timelineCommand(change func(context.Context, string, string) (world.Timeline, error)) endpoint {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var empty struct{}
		if err = readJSON(w, r, &empty); err != nil {
			return nil, err
		}
		return change(r.Context(), token, r.PathValue("id"))
	}
}

func timelineBearer(r *http.Request) (string, error) {
	scheme, key, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || !strings.HasPrefix(key, "tl.") || !tokenFormat.MatchString(key[3:]) {
		return "", apiError{401, "unauthorized", "请使用本机报名时领取的时间线凭据。"}
	}
	return key, nil
}

func registerTimelines(s *world.Store, register func(string, string, bool, endpoint)) {
	register("/api/timelines", http.MethodGet, true, func(_ http.ResponseWriter, r *http.Request) (any, error) {
		list, err := s.Timelines(r.Context())
		return map[string]any{"timelines": list}, err
	})
	register("/api/timelines/create", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var input struct {
			RequestID string `json:"request_id"`
		}
		if err = readJSON(w, r, &input); err != nil {
			return nil, err
		}
		return s.CreateTimeline(r.Context(), token, input.RequestID)
	})
	const experiment = "/api/timelines/{id}"
	register(experiment, http.MethodGet, true, func(_ http.ResponseWriter, r *http.Request) (any, error) {
		return s.CompareTimeline(r.Context(), r.PathValue("id"))
	})
	register(experiment+"/consent", http.MethodPut, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var input struct {
			Checkpoint string `json:"checkpoint"`
			Observed   *int64 `json:"observed_cursor"`
		}
		if err = readJSON(w, r, &input); err != nil {
			return nil, err
		}
		return s.ConsentTimeline(r.Context(), token, r.PathValue("id"), input.Checkpoint, input.Observed)
	})
	register(experiment+"/start", http.MethodPost, false, timelineCommand(s.StartTimeline))
	register(experiment+"/cancel", http.MethodPost, false, timelineCommand(s.CancelTimeline))
	register(experiment+"/leave", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var empty struct{}
		if err = readJSON(w, r, &empty); err != nil {
			return nil, err
		}
		if err = s.LeaveTimeline(r.Context(), token, r.PathValue("id")); err != nil {
			return nil, err
		}
		return map[string]bool{"left": true}, nil
	})
	register(experiment+"/{lane}/observe", http.MethodGet, false, func(_ http.ResponseWriter, r *http.Request) (any, error) {
		token, err := timelineBearer(r)
		if err != nil {
			return nil, err
		}
		after, err := cursor(r)
		if err != nil {
			return nil, err
		}
		return s.ObserveTimeline(r.Context(), r.PathValue("id"), r.PathValue("lane"), token, after)
	})
	register(experiment+"/{lane}/actions", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := timelineBearer(r)
		if err != nil {
			return nil, err
		}
		var action world.Action
		if err = readJSON(w, r, &action); err != nil {
			return nil, err
		}
		return s.ActTimeline(r.Context(), r.PathValue("id"), r.PathValue("lane"), token, action)
	})
	register(experiment+"/{lane}/events", http.MethodGet, true, func(_ http.ResponseWriter, r *http.Request) (any, error) {
		after, err := cursor(r)
		if err != nil {
			return nil, err
		}
		return s.TimelineEvents(r.Context(), r.PathValue("id"), r.PathValue("lane"), after)
	})
}
