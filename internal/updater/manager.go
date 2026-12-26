package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	ErrUpdateInProgress = errors.New("an update is already in progress")
	ErrRequestQueued    = errors.New("an update request is already queued")
)

const (
	releaseAPIURL = "https://api.github.com/repos/shejby/hex/releases/latest"
	requestPath   = "/run/hex-update/request"
	statusPath    = "/var/lib/hex-update/status.json"
)

var releaseTagPattern = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.([0-9]+)$`)

type Release struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt time.Time `json:"published_at"`
}

type ReleaseInfo struct {
	InstalledVersion string    `json:"installed_version"`
	LatestVersion    string    `json:"latest_version"`
	UpdateAvailable  bool      `json:"update_available"`
	Name             string    `json:"name"`
	Notes            string    `json:"notes"`
	ReleaseURL       string    `json:"release_url"`
	PublishedAt      time.Time `json:"published_at"`
}

type Status struct {
	State      string    `json:"state"`
	Version    string    `json:"version,omitempty"`
	Message    string    `json:"message"`
	UpdatedAt  time.Time `json:"updated_at,omitempty"`
}

type Manager struct {
	installedVersion string
	requestFile      string
	statusFile       string
	client           *http.Client
	releaseURL       string
}

func NewManager(installedVersion string) *Manager {
	return &Manager{
		installedVersion: installedVersion,
		requestFile:      requestPath,
		statusFile:       statusPath,
		client:           &http.Client{Timeout: 8 * time.Second},
		releaseURL:       releaseAPIURL,
	}
}

func (m *Manager) Check(ctx context.Context) (ReleaseInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.releaseURL, nil)
	if err != nil {
		return ReleaseInfo{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "HEX-update-check")
	resp, err := m.client.Do(req)
	if err != nil {
		return ReleaseInfo{}, fmt.Errorf("check latest HEX release: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, fmt.Errorf("release service returned HTTP %d", resp.StatusCode)
	}
	var release Release
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if err := decoder.Decode(&release); err != nil {
		return ReleaseInfo{}, fmt.Errorf("decode latest HEX release: %w", err)
	}
	if !releaseTagPattern.MatchString(release.TagName) {
		return ReleaseInfo{}, errors.New("latest release has an invalid version tag")
	}
	if !strings.HasPrefix(release.HTMLURL, "https://github.com/shejby/hex/releases/tag/") {
		return ReleaseInfo{}, errors.New("latest release URL is not an official HEX release")
	}
	return ReleaseInfo{
		InstalledVersion: m.installedVersion,
		LatestVersion:    release.TagName,
		UpdateAvailable:  isNewer(release.TagName, m.installedVersion),
		Name:             release.Name,
		Notes:            release.Body,
		ReleaseURL:       release.HTMLURL,
		PublishedAt:      release.PublishedAt,
	}, nil
}

func (m *Manager) Status() (Status, error) {
	data, err := os.ReadFile(m.statusFile)
	if errors.Is(err, os.ErrNotExist) {
		return Status{State: "idle", Message: "No update has been run yet."}, nil
	}
	if err != nil {
		return Status{}, fmt.Errorf("read update status: %w", err)
	}
	var status Status
	if err := json.Unmarshal(data, &status); err != nil {
		return Status{}, errors.New("update status file is invalid")
	}
	switch status.State {
	case "checking", "downloading", "verifying", "installing", "succeeded", "failed":
	default:
		return Status{}, errors.New("update status has an unknown state")
	}
	if isInProgress(status.State) && !status.UpdatedAt.IsZero() && time.Since(status.UpdatedAt) > 30*time.Minute {
		status.State = "failed"
		status.Message = "Update status is stale. Check journalctl -u hex-update.service before retrying."
	}
	return status, nil
}

func (m *Manager) Request() error {
	status, err := m.Status()
	if err != nil {
		return err
	}
	switch status.State {
	case "checking", "downloading", "verifying", "installing":
		return ErrUpdateInProgress
	}
	file, err := os.OpenFile(m.requestFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		return ErrRequestQueued
	}
	if err != nil {
		return fmt.Errorf("request update: %w", err)
	}
	if _, err := io.WriteString(file, "apply\n"); err != nil {
		_ = file.Close()
		_ = os.Remove(m.requestFile)
		return fmt.Errorf("write update request: %w", err)
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(m.requestFile)
		return fmt.Errorf("close update request: %w", err)
	}
	return nil
}

func isInProgress(state string) bool {
	switch state {
	case "checking", "downloading", "verifying", "installing":
		return true
	default:
		return false
	}
}

func isNewer(latest, installed string) bool {
	latestParts, latestOK := versionParts(latest)
	if !latestOK {
		return false
	}
	installedParts, installedOK := versionParts(installed)
	if !installedOK {
		return installed != latest
	}
	for i := range latestParts {
		if latestParts[i] != installedParts[i] {
			return latestParts[i] > installedParts[i]
		}
	}
	return false
}

func versionParts(version string) ([3]uint64, bool) {
	match := releaseTagPattern.FindStringSubmatch(version)
	if match == nil {
		return [3]uint64{}, false
	}
	var parts [3]uint64
	for i := range parts {
		value, err := strconv.ParseUint(match[i+1], 10, 64)
		if err != nil {
			return [3]uint64{}, false
		}
		parts[i] = value
	}
	return parts, true
}
