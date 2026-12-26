package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeOnboardingStore struct {
	complete bool
}

func (f *fakeOnboardingStore) CompleteOnboarding(context.Context) error {
	f.complete = true
	return nil
}

func TestCompleteOnboarding(t *testing.T) {
	store := &fakeOnboardingStore{}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/onboarding/complete", nil)
	completeOnboarding(store).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK || !store.complete {
		t.Fatalf("status=%d complete=%t body=%s", recorder.Code, store.complete, recorder.Body.String())
	}
}
