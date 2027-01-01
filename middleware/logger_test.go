package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/dhawalhost/gokit/middleware"
)

func TestLogger_MasksCredentialsInPath(t *testing.T) {
	core, logs := observer.New(zap.InfoLevel)
	r := chi.NewRouter()
	r.Use(middleware.Logger(zap.New(core)))
	r.Post("/in/{token}", func(http.ResponseWriter, *http.Request) {})
	r.Get("/users/{id}", func(http.ResponseWriter, *http.Request) {})

	tests := []struct{ method, path, want string }{
		{"POST", "/in/s3cret", "/in/********"},
		{"GET", "/in/s3cret", "/in/********"}, // refused with 405, but still logged
		{"GET", "/users/42", "/users/42"},
	}
	for _, tc := range tests {
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.path, nil))
		if got := logs.TakeAll()[0].ContextMap()["path"]; got != tc.want {
			t.Errorf("%s %s: logged %v, want %q", tc.method, tc.path, got, tc.want)
		}
	}
}
