package httpserver

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestLoggingExcludesPersonalRequestData(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/ingest/{profile}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	var output bytes.Buffer
	logger := log.New(&output, "", 0)
	handler := requestLoggingWithLogger(mux, logger)

	req := httptest.NewRequest(http.MethodPost, "/api/ingest/private-profile-id?token=private-query", strings.NewReader("private health record"))
	req.Header.Set("Authorization", "Bearer private-token")
	req.Header.Set("User-Agent", "private-client")
	req.RemoteAddr = "192.0.2.42:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusAccepted)
	}
	line := output.String()
	if !strings.Contains(line, "http_request") || !strings.Contains(line, "/api/ingest/{profile}") {
		t.Fatalf("log line missing safe route metadata: %q", line)
	}
	for _, secret := range []string{
		"private-profile-id",
		"private-query",
		"private-token",
		"private-client",
		"192.0.2.42",
		"private health record",
	} {
		if strings.Contains(line, secret) {
			t.Errorf("log contains request data %q: %s", secret, line)
		}
	}
}

func TestRequestLoggingUsesUnmatchedForUnknownRoute(t *testing.T) {
	var output bytes.Buffer
	handler := requestLoggingWithLogger(http.NotFoundHandler(), log.New(&output, "", 0))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/private/path/with-id?secret=1", nil))
	if !strings.Contains(output.String(), "route=\"unmatched\"") {
		t.Fatalf("expected unmatched route label, got %q", output.String())
	}
	if strings.Contains(output.String(), "private/path") || strings.Contains(output.String(), "secret=1") {
		t.Fatalf("log contains URL details: %q", output.String())
	}
}
