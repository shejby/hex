package httpserver

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shejby/hex/internal/updater"
)

type fakeUpdateManager struct {
	info       updater.ReleaseInfo
	status     updater.Status
	checkErr   error
	statusErr  error
	requestErr error
	requested  bool
}

func (f *fakeUpdateManager) Check(context.Context) (updater.ReleaseInfo, error) {
	return f.info, f.checkErr
}
func (f *fakeUpdateManager) Status() (updater.Status, error) {
	return f.status, f.statusErr
}
func (f *fakeUpdateManager) Request() error {
	if f.requestErr == nil {
		f.requested = true
	}
	return f.requestErr
}

func TestUpdateCheckAPI(t *testing.T) {
	manager := &fakeUpdateManager{info: updater.ReleaseInfo{
		InstalledVersion: "v1.0.0", LatestVersion: "v1.1.0", UpdateAvailable: true,
		Name: "HEX 1.1.0", Notes: "Synthetic notes",
		ReleaseURL:  "https://github.com/shejby/hex/releases/tag/v1.1.0",
		PublishedAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}}
	server := newWithUpdateManager(nil, manager)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/updates", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "v1.1.0") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestUpdateStatusAPI(t *testing.T) {
	manager := &fakeUpdateManager{status: updater.Status{State: "installing", Message: "Synthetic progress"}}
	server := newWithUpdateManager(nil, manager)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/updates/status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "installing") {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestUpdateRequestRequiresSameOrigin(t *testing.T) {
	manager := &fakeUpdateManager{}
	server := newWithUpdateManager(nil, manager)
	for _, origin := range []string{"", "https://attacker.example", "javascript://localhost", "https://hex.local"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/updates", nil)
		req.Host = "hex.local"
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || manager.requested {
			t.Fatalf("origin=%q status=%d requested=%t", origin, rec.Code, manager.requested)
		}
	}
}

func TestUpdateRequestAcceptedOnlyFromSameOrigin(t *testing.T) {
	manager := &fakeUpdateManager{}
	server := newWithUpdateManager(nil, manager)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/updates", nil)
	req.Host = "hex.local"
	req.Header.Set("Origin", "https://hex.local")
	req.Header.Set("X-Forwarded-Proto", "https")
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted || !manager.requested {
		t.Fatalf("status=%d requested=%t body=%s", rec.Code, manager.requested, rec.Body.String())
	}
}

func TestUpdateRequestRejectsUnknownLengthBody(t *testing.T) {
	manager := &fakeUpdateManager{}
	server := newWithUpdateManager(nil, manager)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/updates", strings.NewReader("body"))
	req.ContentLength = -1
	req.Host = "hex.local"
	req.Header.Set("Origin", "http://hex.local")
	server.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || manager.requested {
		t.Fatalf("status=%d requested=%t body=%s", rec.Code, manager.requested, rec.Body.String())
	}
}

func TestUpdateRequestRejectsBodyAndConcurrentRequest(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		err  error
		want int
	}{
		{name: "body", body: "arbitrary", want: http.StatusBadRequest},
		{name: "queued", err: updater.ErrRequestQueued, want: http.StatusConflict},
		{name: "in progress", err: updater.ErrUpdateInProgress, want: http.StatusConflict},
		{name: "missing service", err: errors.New("permission denied"), want: http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			manager := &fakeUpdateManager{requestErr: test.err}
			server := newWithUpdateManager(nil, manager)
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/updates", strings.NewReader(test.body))
			req.Host = "hex.local"
			req.Header.Set("Origin", "http://hex.local")
			server.ServeHTTP(rec, req)
			if rec.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, test.want, rec.Body.String())
			}
			if test.body != "" && manager.requested {
				t.Fatal("body-bearing request must not be queued")
			}
		})
	}
}
