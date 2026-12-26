package httpserver

import (
	"mime"
	"net/http"
	"strings"

	"github.com/shejby/hex/internal/healthimport"
	"github.com/shejby/hex/internal/storage"
)

type ingestTokenStatus struct {
	Configured bool `json:"configured"`
}

type ingestTokenResponse struct {
	Token string `json:"token"`
}

func getIngestTokenStatus(tokens IngestTokenStore, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tokens == nil {
			writeError(w, http.StatusServiceUnavailable, "ingest token storage is unavailable")
			return
		}
		profile, ok := currentProfile(w, r, profiles)
		if !ok {
			return
		}
		configured, err := tokens.HasIngestToken(r.Context(), profile.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not read ingest token status")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, ingestTokenStatus{Configured: configured})
	}
}

func createIngestToken(tokens IngestTokenStore, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tokens == nil {
			writeError(w, http.StatusServiceUnavailable, "ingest token storage is unavailable")
			return
		}
		profile, ok := currentProfile(w, r, profiles)
		if !ok {
			return
		}
		if profile.Name == "" {
			writeError(w, http.StatusConflict, "complete profile setup before connecting HealthExport")
			return
		}
		token, err := tokens.CreateIngestToken(r.Context(), profile.ID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not create ingest token")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, ingestTokenResponse{Token: token})
	}
}

func revokeIngestToken(tokens IngestTokenStore, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tokens == nil {
			writeError(w, http.StatusServiceUnavailable, "ingest token storage is unavailable")
			return
		}
		profile, ok := currentProfile(w, r, profiles)
		if !ok {
			return
		}
		if err := tokens.RevokeIngestToken(r.Context(), profile.ID); err != nil {
			writeError(w, http.StatusInternalServerError, "could not revoke ingest token")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func currentProfile(w http.ResponseWriter, r *http.Request, profiles ProfileStore) (storage.Profile, bool) {
	if profiles == nil {
		writeError(w, http.StatusServiceUnavailable, "profile storage is unavailable")
		return storage.Profile{}, false
	}
	profile, err := profiles.GetProfile(r.Context())
	if err != nil {
		writeReadError(w, err)
		return storage.Profile{}, false
	}
	return profile, true
}

func ingestDocument(tokens IngestTokenStore, importer ProfileImporter, reader Reader, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if tokens == nil || importer == nil {
			writeError(w, http.StatusServiceUnavailable, "authenticated ingestion is unavailable")
			return
		}
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "valid bearer token required")
			return
		}
		profileID, err := tokens.ResolveIngestToken(r.Context(), parts[1])
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, http.StatusUnauthorized, "valid bearer token required")
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}
		if streaming, ok := any(importer).(StreamingImporter); ok {
			result, err := streaming.ImportReader(r.Context(), profileID, r.Body, maxImportBytes)
			if err == nil && !result.Duplicate {
				_ = precomputeRunningCaches(r.Context(), reader, profiles)
			}
			writeImportResponse(w, result, err)
			return
		}
		doc, err := healthimport.Decode(r.Body, maxImportBytes)
		if err != nil {
			writeImportError(w, err)
			return
		}
		result, err := importer.ImportForProfile(r.Context(), profileID, doc)
		if err == nil && !result.Duplicate {
			_ = precomputeRunningCaches(r.Context(), reader, profiles)
		}
		writeImportResponse(w, result, err)
	}
}
