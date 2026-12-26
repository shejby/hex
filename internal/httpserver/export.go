package httpserver

import (
	"errors"
	"net/http"

	"github.com/shejby/hex/internal/storage"
)

func exportWorkoutsCSV(source any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		exporter, ok := source.(WorkoutCSVExporter)
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "workout export is unavailable")
			return
		}
		from, to := r.URL.Query().Get("from"), r.URL.Query().Get("to")
		if err := storage.ValidateWorkoutDateRange(from, to); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="hex-workouts.csv"`)
		w.Header().Set("Cache-Control", "no-store")
		if _, err := exporter.WriteWorkoutsCSV(r.Context(), w, from, to); err != nil {
			// Headers may already be committed; do not leak database or source details.
			if errors.Is(err, storage.ErrInvalidFilter) {
				return
			}
			// A partial download will fail CSV parsing/import rather than being mistaken
			// for a complete export.
			return
		}
	}
}
