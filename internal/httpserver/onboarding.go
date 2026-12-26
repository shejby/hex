package httpserver

import (
	"net/http"
	"context"
)

func completeOnboarding(source any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store, ok := source.(OnboardingStore)
		if !ok { writeError(w, http.StatusServiceUnavailable, "onboarding storage is unavailable"); return }
		if err := store.CompleteOnboarding(r.Context()); err != nil { writeError(w, http.StatusInternalServerError, "could not complete onboarding"); return }
		writeJSON(w, http.StatusOK, map[string]bool{"complete": true})
	}
}
