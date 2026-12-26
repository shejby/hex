package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"

	"github.com/shejby/hex/internal/buildinfo"
	"github.com/shejby/hex/internal/healthimport"
	"github.com/shejby/hex/internal/storage"
)

const maxImportBytes int64 = 16 << 20

type Importer interface {
	Import(context.Context, healthimport.Document) (storage.ImportResult, error)
}

type healthResponse struct {
	Status  string `json:"status"`
	Service string `json:"service"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// New returns the HTTP handler for the HEX API.
func New(importer Importer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /metrics", metrics)
	mux.HandleFunc("POST /api/imports", importDocument(importer))
	return securityHeaders(mux)
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{
		Status:  "ok",
		Service: "hex",
	})
}

// metrics exposes build metadata in Prometheus text exposition format.
func metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = fmt.Fprintf(
		w,
		"# HELP hex_build_info Build information for this HEX binary.\n"+
			"# TYPE hex_build_info gauge\n"+
			"hex_build_info{version=%s,commit=%s,build_time=%s} 1\n",
		strconv.Quote(buildinfo.Version),
		strconv.Quote(buildinfo.Commit),
		strconv.Quote(buildinfo.BuildTime),
	)
}

func importDocument(importer Importer) http.HandlerFunc {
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

		doc, err := healthimport.Decode(r.Body, maxImportBytes)
		if err != nil {
			if errors.Is(err, healthimport.ErrTooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "health export exceeds the 16 MiB request limit")
				return
			}
			writeError(w, http.StatusBadRequest, "invalid or unsupported health export")
			return
		}

		result, err := importer.Import(r.Context(), doc)
		if err != nil {
			// Import errors can contain internal storage details; do not expose them.
			writeError(w, http.StatusInternalServerError, "could not store health export")
			return
		}

		status := http.StatusCreated
		if result.Duplicate {
			status = http.StatusOK
		}
		writeJSON(w, status, result)
	}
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
