package observability

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"

	mw "github.com/dhawalhost/gokit/middleware"
)

// routePattern extracts the matched route template (e.g. "/users/{id}")
// from Chi context to avoid high-cardinality Prometheus time series. Call it after the
// request has been routed. Requests that matched no route share one label, because their
// paths are chosen by the caller and would otherwise create unlimited series.
func routePattern(r *http.Request) string {
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		return r.URL.Path
	}
	if p := rctx.RoutePattern(); p != "" {
		return p
	}
	return unmatchedRoute
}

const unmatchedRoute = "unmatched"

// HTTPMetrics returns a middleware that records Prometheus metrics for each request
// into the provided Registry.
func HTTPMetrics(reg *Registry) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if reg == nil {
				next.ServeHTTP(w, r)
				return
			}

			if reg.httpInFlight != nil {
				reg.httpInFlight.Inc()
				defer reg.httpInFlight.Dec()
			}
			rec := &mw.StatusRecorder{ResponseWriter: w, Status: http.StatusOK}
			start := time.Now()
			next.ServeHTTP(rec, r)
			elapsed := time.Since(start).Seconds()
			status := strconv.Itoa(rec.Status)
			path := routePattern(r)
			if reg.httpDuration != nil {
				reg.httpDuration.WithLabelValues(r.Method, path, status).Observe(elapsed)
			}
			if reg.httpRequestsTotal != nil {
				reg.httpRequestsTotal.WithLabelValues(r.Method, path, status).Inc()
			}
		})
	}
}

// Metrics returns a middleware that records Prometheus metrics for each request.
// InitMetrics must be called before this middleware is used.
func Metrics() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			HTTPMetrics(DefaultRegistry())(next).ServeHTTP(w, r)
		})
	}
}

// Tracing returns a middleware that creates a span for each request.
func Tracing(serviceName string) func(http.Handler) http.Handler {
	tracer := otel.Tracer(serviceName)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// The route isn't known until the request has been served, so the span gets its
			// full name afterwards. The raw path could hold credentials.
			ctx, span := tracer.Start(r.Context(), r.Method)
			defer span.End()
			span.SetAttributes(attribute.String("http.method", r.Method))
			rec := &mw.StatusRecorder{ResponseWriter: w, Status: http.StatusOK}
			r = r.WithContext(ctx)
			next.ServeHTTP(rec, r)
			path := routePattern(r)
			span.SetName(fmt.Sprintf("%s %s", r.Method, path))
			span.SetAttributes(attribute.String("http.path", path), attribute.Int("http.status_code", rec.Status))
			if rec.Status >= 500 {
				span.SetStatus(codes.Error, http.StatusText(rec.Status))
			}
		})
	}
}
