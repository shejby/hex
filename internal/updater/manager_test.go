package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheckLatestRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != "HEX-update-check" {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		_ = json.NewEncoder(w).Encode(Release{
			TagName: "v1.2.0", Name: "HEX 1.2.0", Body: "Synthetic release notes",
			HTMLURL:     "https://github.com/shejby/hex/releases/tag/v1.2.0",
			PublishedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		})
	}))
	defer server.Close()

	manager := NewManager("v1.1.9")
	manager.releaseURL = server.URL
	manager.client = server.Client()
	info, err := manager.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.InstalledVersion != "v1.1.9" || info.LatestVersion != "v1.2.0" || !info.UpdateAvailable {
		t.Fatalf("unexpected release info: %+v", info)
	}
	if info.Notes != "Synthetic release notes" {
		t.Fatalf("release notes = %q", info.Notes)
	}
}

func TestCheckRejectsNonOfficialReleaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(Release{TagName: "v1.2.0", HTMLURL: "https://example.com/release"})
	}))
	defer server.Close()
	manager := NewManager("v1.1.0")
	manager.releaseURL, manager.client = server.URL, server.Client()
	if _, err := manager.Check(context.Background()); err == nil {
		t.Fatal("expected invalid release URL to be rejected")
	}
}

func TestRequestCreatesSingleFixedRequest(t *testing.T) {
	dir := t.TempDir()
	manager := NewManager("v1.0.0")
	manager.requestFile = filepath.Join(dir, "request")
	manager.statusFile = filepath.Join(dir, "status.json")
	if err := manager.Request(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(manager.requestFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "apply\n" {
		t.Fatalf("request content = %q", data)
	}
	if err := manager.Request(); err == nil || !strings.Contains(err.Error(), "already queued") {
		t.Fatalf("second request error = %v", err)
	}
}

func TestRequestRejectsConcurrentStatus(t *testing.T) {
	dir := t.TempDir()
	manager := NewManager("v1.0.0")
	manager.requestFile = filepath.Join(dir, "request")
	manager.statusFile = filepath.Join(dir, "status.json")
	if err := os.WriteFile(manager.statusFile, []byte(`{"state":"installing"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.Request(); err == nil || !strings.Contains(err.Error(), "in progress") {
		t.Fatalf("request error = %v", err)
	}
}

func TestStatusDefaultsToIdleAndRejectsUnknownState(t *testing.T) {
	manager := NewManager("v1.0.0")
	manager.statusFile = filepath.Join(t.TempDir(), "missing.json")
	status, err := manager.Status()
	if err != nil || status.State != "idle" {
		t.Fatalf("status=%+v err=%v", status, err)
	}
	if err := os.WriteFile(manager.statusFile, []byte(`{"state":"run-arbitrary-command"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Status(); err == nil {
		t.Fatal("expected unknown status to be rejected")
	}
}

func TestStatusMarksStaleUpdateAsFailed(t *testing.T) {
	manager := NewManager("v1.0.0")
	manager.statusFile = filepath.Join(t.TempDir(), "status.json")
	stale := time.Now().Add(-31 * time.Minute).UTC().Format(time.RFC3339)
	data := []byte(`{"state":"installing","updated_at":"` + stale + `"}`)
	if err := os.WriteFile(manager.statusFile, data, 0600); err != nil {
		t.Fatal(err)
	}
	status, err := manager.Status()
	if err != nil {
		t.Fatal(err)
	}
	if status.State != "failed" || !strings.Contains(status.Message, "stale") {
		t.Fatalf("status = %+v", status)
	}
}

func TestIsNewer(t *testing.T) {
	tests := []struct {
		latest, installed string
		want              bool
	}{
		{"v1.2.0", "v1.1.9", true},
		{"v1.2.0", "v1.2.0", false},
		{"v1.1.9", "v1.2.0", false},
		{"v2.0.0", "dev", true},
		{"v1.2.0", "unknown", true},
		{"v1.2.0", "v1.2.0-rc.1", true},
		{"v1.2.0", "invalid", true},
	}
	for _, test := range tests {
		if got := isNewer(test.latest, test.installed); got != test.want {
			t.Errorf("isNewer(%q, %q) = %t, want %t", test.latest, test.installed, got, test.want)
		}
	}
}
