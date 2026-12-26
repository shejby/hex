package httpserver

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/shejby/hex/internal/updater"
)

func checkUpdates(manager UpdateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if manager == nil {
			writeError(w, http.StatusServiceUnavailable, "update service is unavailable")
			return
		}
		info, err := manager.Check(r.Context())
		if err != nil {
			writeError(w, http.StatusBadGateway, "could not check the latest HEX release")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, info)
	}
}

func updateStatus(manager UpdateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if manager == nil {
			writeError(w, http.StatusServiceUnavailable, "update service is unavailable")
			return
		}
		status, err := manager.Status()
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "could not read update status")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, status)
	}
}

func requestUpdate(manager UpdateManager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if manager == nil {
			writeError(w, http.StatusServiceUnavailable, "update service is unavailable")
			return
		}
		if !sameOriginRequest(r) {
			writeError(w, http.StatusForbidden, "update requests must come from the HEX interface")
			return
		}
		if r.ContentLength > 0 {
			writeError(w, http.StatusBadRequest, "update requests do not accept a request body")
			return
		}
		if r.Body != nil {
			body, err := io.ReadAll(io.LimitReader(r.Body, 1))
			if err != nil || len(body) != 0 {
				writeError(w, http.StatusBadRequest, "update requests do not accept a request body")
				return
			}
		}
		if err := manager.Request(); err != nil {
			switch {
			case errors.Is(err, updater.ErrUpdateInProgress), errors.Is(err, updater.ErrRequestQueued):
				writeError(w, http.StatusConflict, err.Error())
			default:
				writeError(w, http.StatusServiceUnavailable, "could not queue the update; check that the update service is installed")
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusAccepted, map[string]string{
			"state":   "queued",
			"message": "Update queued. HEX will restart briefly when installation begins.",
		})
	}
}

func sameOriginRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || r.Host == "" {
		return false
	}
	parsed, err := url.Parse(origin)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	expectedScheme := "http"
	if r.TLS != nil {
		expectedScheme = "https"
	}
	if forwardedProto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); forwardedProto != "" {
		if forwardedProto != "http" && forwardedProto != "https" {
			return false
		}
		expectedScheme = forwardedProto
	}
	return strings.EqualFold(parsed.Host, r.Host) && strings.EqualFold(parsed.Scheme, expectedScheme)
}
