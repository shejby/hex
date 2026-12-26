package httpserver

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shejby/hex/internal/healthimport"
	"github.com/shejby/hex/internal/storage"
)

type fakeBearerTokens struct {
	token      string
	profileID  int64
	configured bool
	revoked    bool
}

func (f *fakeBearerTokens) CreateIngestToken(context.Context, int64) (string, error) {
	f.configured = true
	f.revoked = false
	return f.token, nil
}

func (f *fakeBearerTokens) HasIngestToken(context.Context, int64) (bool, error) {
	return f.configured && !f.revoked, nil
}

func (f *fakeBearerTokens) RevokeIngestToken(context.Context, int64) error {
	f.revoked = true
	f.configured = false
	return nil
}

func (f *fakeBearerTokens) ResolveIngestToken(_ context.Context, token string) (int64, error) {
	if token != f.token || f.revoked {
		return 0, storage.ErrNotFound
	}
	return f.profileID, nil
}

type fakeProfileImporter struct {
	*fakeImporter
	profileID int64
}

func (f *fakeProfileImporter) ImportForProfile(_ context.Context, profileID int64, doc healthimport.Document) (storage.ImportResult, error) {
	f.profileID = profileID
	f.called = true
	f.doc = doc
	return f.result, f.err
}

func TestBearerIngestRequiresValidToken(t *testing.T) {
	base := &fakeImporter{result: storage.ImportResult{ID: 8, WorkoutCount: 1}}
	importer := &fakeProfileImporter{fakeImporter: base}
	profiles := &fakeProfileStore{profile: storage.Profile{ID: 1, Name: "Synthetic Runner"}}
	tokens := &fakeBearerTokens{token: "synthetic-token", profileID: 1, configured: true}
	server := New(&fakeBearerServer{fakeProfileImporter: importer, fakeProfileStore: profiles, tokens: tokens})
	for _, authorization := range []string{"", "Basic synthetic-token", "Bearer wrong-token"} {
		req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(syntheticExport))
		req.Header.Set("Content-Type", "application/json")
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("authorization %q: status=%d body=%s", authorization, rec.Code, rec.Body.String())
		}
	}
	if importer.called {
		t.Fatal("unauthorized request reached importer")
	}
	req := httptest.NewRequest(http.MethodPost, "/api/ingest", strings.NewReader(syntheticExport))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer synthetic-token")
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !importer.called || importer.profileID != 1 {
		t.Fatalf("import called=%t profile=%d", importer.called, importer.profileID)
	}
}

func TestIngestTokenManagementReturnsTokenOnceAndCanRevoke(t *testing.T) {
	profiles := &fakeProfileStore{profile: storage.Profile{ID: 1, Name: "Synthetic Runner"}}
	tokens := &fakeBearerTokens{token: "one-time-token", profileID: 1}
	server := New(&fakeBearerServer{fakeProfileImporter: &fakeProfileImporter{fakeImporter: &fakeImporter{}}, fakeProfileStore: profiles, tokens: tokens})
	create := httptest.NewRecorder()
	server.ServeHTTP(create, httptest.NewRequest(http.MethodPost, "/api/ingest-token", nil))
	if create.Code != http.StatusCreated || !strings.Contains(create.Body.String(), "one-time-token") {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	if create.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("token response must not be cached")
	}
	status := httptest.NewRecorder()
	server.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/ingest-token", nil))
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), `"configured":true`) || strings.Contains(status.Body.String(), "one-time-token") {
		t.Fatalf("status response=%d body=%s", status.Code, status.Body.String())
	}
	revoke := httptest.NewRecorder()
	server.ServeHTTP(revoke, httptest.NewRequest(http.MethodDelete, "/api/ingest-token", nil))
	if revoke.Code != http.StatusNoContent || tokens.configured {
		t.Fatalf("revoke status=%d configured=%t", revoke.Code, tokens.configured)
	}
}

type fakeBearerServer struct {
	*fakeProfileImporter
	*fakeProfileStore
	tokens *fakeBearerTokens
}

func (f *fakeBearerServer) CreateIngestToken(ctx context.Context, profileID int64) (string, error) {
	return f.tokens.CreateIngestToken(ctx, profileID)
}

func (f *fakeBearerServer) HasIngestToken(ctx context.Context, profileID int64) (bool, error) {
	return f.tokens.HasIngestToken(ctx, profileID)
}

func (f *fakeBearerServer) RevokeIngestToken(ctx context.Context, profileID int64) error {
	return f.tokens.RevokeIngestToken(ctx, profileID)
}

func (f *fakeBearerServer) ResolveIngestToken(ctx context.Context, token string) (int64, error) {
	return f.tokens.ResolveIngestToken(ctx, token)
}
