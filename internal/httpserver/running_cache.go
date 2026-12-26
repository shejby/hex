package httpserver

import (
	"context"
	"fmt"
	"net/http/httptest"
)

// precomputeRunningCaches reuses the same response builders as the API handlers.
// The handlers persist their results in SQLite, so startup and post-import warmups
// populate the database before the browser needs the data.
func precomputeRunningCaches(ctx context.Context, reader Reader, profiles ProfileStore) error {
	if reader == nil || profiles == nil {
		return nil
	}
	// Only the real SQLite store exposes both persistent caches. Avoid invoking
	// the expensive builders for lightweight test doubles or alternate readers.
	if _, ok := reader.(interface {
		GetRunningAnalyticsCache(context.Context, string) ([]byte, bool, error)
		SetRunningAnalyticsCache(context.Context, string, []byte) error
	}); !ok {
		return nil
	}
	if _, ok := reader.(interface {
		GetRunningEffortsCache(context.Context) ([]byte, bool, error)
		SetRunningEffortsCache(context.Context, []byte) error
	}); !ok {
		return nil
	}
	analytics := httptest.NewRecorder()
	analyticsRequest := httptest.NewRequest("GET", "/api/running/analytics", nil).WithContext(ctx)
	runningAnalytics(reader, profiles)(analytics, analyticsRequest)
	if analytics.Code >= 400 {
		return fmt.Errorf("precompute running analytics: HTTP %d", analytics.Code)
	}

	efforts := httptest.NewRecorder()
	effortsRequest := httptest.NewRequest("GET", "/api/running/efforts", nil).WithContext(ctx)
	runningEfforts(reader)(efforts, effortsRequest)
	if efforts.Code >= 400 {
		return fmt.Errorf("precompute running efforts: HTTP %d", efforts.Code)
	}
	return nil
}
