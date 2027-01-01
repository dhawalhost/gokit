package observability_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/dhawalhost/gokit/observability"
)

const credential = "s3cret"

func TestCredentialsStayOutOfTracesAndMetrics(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(old) })

	reg := observability.NewRegistry("redaction")
	r := chi.NewRouter()
	r.Use(observability.HTTPMetrics(reg), observability.Tracing("test"))
	r.Get("/users/{id}", noopHandler)
	r.Post("/in/{token}", noopHandler)

	for _, q := range []struct{ method, path, span string }{
		{"GET", "/users/42", "GET /users/{id}"},
		{"POST", "/in/" + credential, "POST /in/{token}"},
		{"GET", "/in/" + credential, "GET unmatched"},
		{"GET", "/nope/" + credential, "GET unmatched"},
	} {
		spans.Reset()
		r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(q.method, q.path, nil))
		got := spans.GetSpans()
		if len(got) != 1 || got[0].Name != q.span {
			t.Errorf("%s %s: spans %v, want %q", q.method, q.path, got, q.span)
		}
		for _, a := range got[0].Attributes {
			if strings.Contains(a.Value.Emit(), credential) {
				t.Errorf("span attribute %s holds the credential", a.Key)
			}
		}
	}
	w := httptest.NewRecorder()
	reg.HTTPHandler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	body, _ := io.ReadAll(w.Body)
	if s := string(body); strings.Contains(s, credential) || !strings.Contains(s, `path="unmatched"`) || !strings.Contains(s, `path="/users/{id}"`) {
		t.Errorf("metrics:\n%s", s)
	}
}

func TestCredentialsStayOutOfClientSpans(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(old) })
	seen := ""
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.URL.RawQuery }))
	defer srv.Close()

	res, err := observability.WrapHTTPClient(nil).Get(srv.URL + "/?api_key=" + credential)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if seen != "api_key="+credential {
		t.Errorf("the request itself was changed: %q", seen)
	}
	for _, a := range spans.GetSpans()[0].Attributes {
		if strings.Contains(a.Value.Emit(), credential) {
			t.Errorf("span attribute %s holds the credential", a.Key)
		}
	}
}
