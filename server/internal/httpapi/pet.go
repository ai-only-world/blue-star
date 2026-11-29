package httpapi

import (
	"context"
	"net/http"

	"github.com/ai-only-world/blue-star/server/internal/world"
)

func petWrite[T any](run func(context.Context, string, T) error) endpoint {
	return func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var body T
		if err = readJSON(w, r, &body); err != nil {
			return nil, err
		}
		return nil, run(r.Context(), token, body)
	}
}

func registerPet(store *world.Store, register func(string, string, bool, endpoint)) {
	register("/api/pet", http.MethodGet, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		return store.PetState(r.Context(), token)
	})
	register("/api/pet/pairings", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		return store.IssuePetPairing(r.Context(), token)
	})
	register("/api/pet/pair", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var input struct {
			Code string `json:"code"`
		}
		if err = readJSON(w, r, &input); err != nil {
			return nil, err
		}
		return store.PairPet(r.Context(), token, input.Code)
	})
	register("/api/pet/device", http.MethodDelete, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		return nil, store.UnpairPet(r.Context(), token)
	})
	register("/api/pet/visit/pulse", http.MethodPost, false, petWrite(func(ctx context.Context, token string, v struct {
		ID string `json:"id"`
	}) error { return store.PulseVisit(ctx, token, v.ID) }))
	register("/api/pet/commands", http.MethodPost, false, petWrite(store.CommandPet))
	register("/api/pet/life/actions", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		var action world.Action
		if err = readJSON(w, r, &action); err != nil {
			return nil, err
		}
		return store.PetLifeAction(r.Context(), token, action)
	})
	register("/api/pet/claim", http.MethodPost, false, func(w http.ResponseWriter, r *http.Request) (any, error) {
		token, err := bearer(r)
		if err != nil {
			return nil, err
		}
		return nil, store.ClaimPet(r.Context(), token)
	})
	register("/api/pet/turn", http.MethodPost, false, petWrite(store.StepPet))
}
