package audit_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/dhawalhost/gokit/audit"
)

func TestAuditMiddleware_MasksCredentialsInPath(t *testing.T) {
	sink := audit.NewMemorySink()
	r := chi.NewRouter()
	r.Use(audit.Middleware(audit.NewRecorder(sink)))
	r.Post("/reset/{token}", func(http.ResponseWriter, *http.Request) {})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/reset/s3cret", nil))

	events := sink.Events()
	if len(events) != 1 {
		t.Fatalf("got %d events", len(events))
	}
	if s := fmt.Sprintf("%+v", events[0]); strings.Contains(s, "s3cret") || !strings.Contains(s, "/reset/********") {
		t.Errorf("recorded %s", s)
	}
}
