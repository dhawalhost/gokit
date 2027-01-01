package redact_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/dhawalhost/gokit/internal/redact"
)

func TestPath(t *testing.T) {
	var got string
	record := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
			got = redact.Path(r)
		})
	}
	noop := func(http.ResponseWriter, *http.Request) {}
	r := chi.NewRouter()
	r.Use(record)
	r.Get("/users/{id}", noop)
	r.Post("/in/{token}", noop)
	r.Post("/confirm/{id}/{sig}", noop)
	r.Route("/auth", func(r chi.Router) { r.Get("/reset/{resetToken}", noop) })

	tests := []struct{ name, method, target, want string }{
		{"ordinary parameters are kept", "GET", "/users/42", "/users/42"},
		{"sensitive parameter", "POST", "/in/s3cret", "/in/********"},
		{"only the sensitive parameter", "POST", "/confirm/abc/f00d", "/confirm/abc/********"},
		{"mounted router", "GET", "/auth/reset/s3cret", "/auth/reset/********"},
		{"escaped value", "POST", "/in/s3%2Fcret", "/in/********"},
		{"wrong method", "GET", "/in/s3cret", "/in/********"},
		{"wrong method on a mounted router", "POST", "/auth/reset/s3cret", "/auth/reset/********"},
		{"unknown path", "GET", "/nope/42", "/nope/42"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(tc.method, tc.target, nil))
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
	if p := redact.Path(httptest.NewRequest("GET", "/x", nil)); p != "/x" {
		t.Errorf("outside chi: got %q", p)
	}
}

func TestURL(t *testing.T) {
	tests := []struct{ in, want string }{
		{"https://a.io/x?page=2&api_key=k&sig=s", "https://a.io/x?page=2&api_key=********&sig=********"},
		{"https://user:pw@a.io/x", "https://user:xxxxx@a.io/x"},
		{"https://a.io/x?%zz=1", "https://a.io/x?%zz=********"},
		{"https://a.io/x?access%5Ftoken=k", "https://a.io/x?access%5Ftoken=********"},
	}
	for _, tc := range tests {
		u, err := url.Parse(tc.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := redact.URL(u); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
		if u.String() != tc.in {
			t.Errorf("the original URL was changed to %q", u)
		}
	}
	if redact.URL(nil) != "" {
		t.Error("nil URL")
	}
}

func TestError(t *testing.T) {
	cause := errors.New("refused")
	err := redact.Error(&url.Error{Op: "Get", URL: "https://a.io/?token=s3cret", Err: cause})
	if strings.Contains(err.Error(), "s3cret") || !errors.Is(err, cause) {
		t.Errorf("got %v", err)
	}
	if redact.Error(cause) != cause || redact.Error(nil) != nil {
		t.Error("other errors must pass through")
	}
}
