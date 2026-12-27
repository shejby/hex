package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/shejby/hex/internal/buildinfo"
	"github.com/shejby/hex/internal/healthimport"
	"github.com/shejby/hex/internal/storage"
	"github.com/shejby/hex/internal/updater"
)

const maxImportBytes int64 = 512 << 20

type Importer interface {
	Import(context.Context, healthimport.Document) (storage.ImportResult, error)
}

type Reader interface {
	ListImports(context.Context, int, int) ([]storage.ImportRecord, storage.Page, error)
	ListWorkouts(context.Context, int, int, string, string) ([]storage.WorkoutSummary, storage.Page, error)
	GetWorkout(context.Context, int64) (storage.WorkoutDetail, error)
}

type WorkoutCSVExporter interface {
	WriteWorkoutsCSV(context.Context, io.Writer, string, string) (int64, error)
}

type ProfileStore interface {
	GetProfile(context.Context) (storage.Profile, error)
	UpdateProfile(context.Context, storage.Profile) (storage.Profile, error)
}

type IngestTokenStore interface {
	CreateIngestToken(context.Context, int64) (string, error)
	HasIngestToken(context.Context, int64) (bool, error)
	RevokeIngestToken(context.Context, int64) error
	ResolveIngestToken(context.Context, string) (int64, error)
}

type StreamingImporter interface {
	ImportReader(context.Context, int64, io.Reader, int64) (storage.ImportResult, error)
}

type ProfileImporter interface {
	ImportForProfile(context.Context, int64, healthimport.Document) (storage.ImportResult, error)
}

type OnboardingStore interface {
	CompleteOnboarding(context.Context) error
}

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type errorResponse struct {
	Error string `json:"error"`
}

type pageResponse[T any] struct {
	Items []T          `json:"items"`
	Page  storage.Page `json:"page"`
}

// UpdateManager provides release discovery, update status, and a fixed update request.
type UpdateManager interface {
	Check(context.Context) (updater.ReleaseInfo, error)
	Status() (updater.Status, error)
	Request() error
}

// New returns the HTTP handler for the HEX API.
func New(importer Importer) http.Handler {
	return newWithUpdateManager(importer, updater.NewManager(buildinfo.Version))
}

func newWithUpdateManager(importer Importer, updates UpdateManager) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /metrics", metrics)
	mux.HandleFunc("GET /api/updates", checkUpdates(updates))
	mux.HandleFunc("GET /api/updates/status", updateStatus(updates))
	mux.HandleFunc("POST /api/updates", requestUpdate(updates))
	reader, _ := importer.(Reader)
	profiles, _ := importer.(ProfileStore)
	tokens, _ := importer.(IngestTokenStore)
	profileImporter, _ := importer.(ProfileImporter)
	// Warm persisted analytics and GPS efforts before serving requests. Existing databases
	// are rebuilt automatically after upgrading to a version with this precompute path.
	_ = precomputeRunningCaches(context.Background(), reader, profiles)
	mux.HandleFunc("POST /api/imports", importDocument(importer, reader, profiles))
	mux.HandleFunc("GET /api/profile", getProfile(profiles))
	mux.HandleFunc("PUT /api/profile", updateProfile(profiles))
	mux.HandleFunc("POST /api/onboarding/complete", completeOnboarding(importer))
	mux.HandleFunc("GET /api/ingest-token", getIngestTokenStatus(tokens, profiles))
	mux.HandleFunc("POST /api/ingest-token", createIngestToken(tokens, profiles))
	mux.HandleFunc("DELETE /api/ingest-token", revokeIngestToken(tokens, profiles))
	mux.HandleFunc("POST /api/ingest", ingestDocument(tokens, profileImporter, reader, profiles))
	mux.HandleFunc("GET /api/imports", listImports(reader))
	mux.HandleFunc("GET /api/workouts", listWorkouts(reader))
	mux.HandleFunc("GET /api/workouts/export.csv", exportWorkoutsCSV(importer))
	mux.HandleFunc("GET /api/workouts/{id}", getWorkout(reader))
	mux.HandleFunc("GET /api/running/summary", runningSummary(reader, profiles))
	mux.HandleFunc("GET /api/running/records", runningRecords(reader))
	mux.HandleFunc("GET /api/running/efforts", runningEfforts(reader))
	mux.HandleFunc("GET /api/running/diagnostics", runningDiagnostics(reader))
	mux.HandleFunc("GET /api/running/analytics", runningAnalytics(reader, profiles))
	mux.HandleFunc("GET /api/recovery/readiness", recoveryReadiness(reader, profiles))
	return requestLogging(securityHeaders(mux))
}

func getProfile(profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if profiles == nil {
			writeError(w, http.StatusServiceUnavailable, "profile storage is unavailable")
			return
		}
		profile, err := profiles.GetProfile(r.Context())
		if err != nil {
			writeReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, profile)
	}
}

func updateProfile(profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if profiles == nil {
			writeError(w, http.StatusServiceUnavailable, "profile storage is unavailable")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		var profile storage.Profile
		decoder := json.NewDecoder(r.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&profile); err != nil {
			writeError(w, http.StatusBadRequest, "invalid profile settings")
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			writeError(w, http.StatusBadRequest, "request must contain one JSON object")
			return
		}
		updated, err := profiles.UpdateProfile(r.Context(), profile)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, updated)
	}
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok", Service: "hex"})
}

func metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(w,
		"# HELP hex_build_info Build information for this HEX binary.\n"+
			"# TYPE hex_build_info gauge\n"+
			"hex_build_info{version=%s,commit=%s,build_time=%s} 1\n",
		strconv.Quote(buildinfo.Version), strconv.Quote(buildinfo.Commit), strconv.Quote(buildinfo.BuildTime))
}

func importDocument(importer Importer, reader Reader, profiles ProfileStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if importer == nil {
			writeError(w, http.StatusServiceUnavailable, "import storage is unavailable")
			return
		}
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
			return
		}
		if streaming, ok := importer.(StreamingImporter); ok {
			result, err := streaming.ImportReader(r.Context(), 1, r.Body, maxImportBytes)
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
		result, err := importer.Import(r.Context(), doc)
		if err == nil && !result.Duplicate {
			_ = precomputeRunningCaches(r.Context(), reader, profiles)
		}
		writeImportResponse(w, result, err)
	}
}

func writeImportResponse(w http.ResponseWriter, result storage.ImportResult, err error) {
	if err != nil {
		writeImportError(w, err)
		return
	}
	status := http.StatusCreated
	if result.Duplicate {
		status = http.StatusOK
	}
	writeJSON(w, status, result)
}

func writeImportError(w http.ResponseWriter, err error) {
	if errors.Is(err, healthimport.ErrTooLarge) {
		writeError(w, http.StatusRequestEntityTooLarge, "health export exceeds the 512 MiB request limit")
		return
	}
	if errors.Is(err, healthimport.ErrInvalidJSON) || errors.Is(err, healthimport.ErrUnsupportedFormat) || errors.Is(err, healthimport.ErrInvalidDocument) {
		writeError(w, http.StatusBadRequest, "invalid or unsupported health export")
		return
	}
	writeError(w, http.StatusInternalServerError, "could not store health export")
}

func listImports(reader Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if reader == nil {
			writeError(w, http.StatusServiceUnavailable, "read storage is unavailable")
			return
		}
		limit, offset, ok := pagination(w, r)
		if !ok {
			return
		}
		items, page, err := reader.ListImports(r.Context(), limit, offset)
		if err != nil {
			writeReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, pageResponse[storage.ImportRecord]{Items: items, Page: page})
	}
}

func listWorkouts(reader Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if reader == nil {
			writeError(w, http.StatusServiceUnavailable, "read storage is unavailable")
			return
		}
		limit, offset, ok := pagination(w, r)
		if !ok {
			return
		}
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		items, page, err := reader.ListWorkouts(r.Context(), limit, offset, from, to)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				writeError(w, http.StatusRequestTimeout, "request cancelled")
				return
			}
			if errors.Is(err, storage.ErrInvalidFilter) {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			writeReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, pageResponse[storage.WorkoutSummary]{Items: items, Page: page})
	}
}

func getWorkout(reader Reader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if reader == nil {
			writeError(w, http.StatusServiceUnavailable, "read storage is unavailable")
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id < 1 {
			writeError(w, http.StatusBadRequest, "workout id must be a positive integer")
			return
		}
		item, err := reader.GetWorkout(r.Context(), id)
		if errors.Is(err, storage.ErrNotFound) {
			writeError(w, http.StatusNotFound, "workout not found")
			return
		}
		if err != nil {
			writeReadError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, item)
	}
}

func pagination(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	limit, offset := 50, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return 0, 0, false
		}
		limit = value
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 1000000 {
			writeError(w, http.StatusBadRequest, "offset must be between 0 and 1000000")
			return 0, 0, false
		}
		offset = value
	}
	return limit, offset, true
}

func writeReadError(w http.ResponseWriter, _ error) {
	writeError(w, http.StatusInternalServerError, "could not read stored data")
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}
