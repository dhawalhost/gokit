// Package redact keeps credentials out of logs, traces, metrics and audit trails.
package redact

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
)

// Placeholder replaces a redacted value.
const Placeholder = "********"

// sensitive lists the fragments that mark a name as holding a credential.
var sensitive = []string{"password", "secret", "token", "authorization", "cookie", "api_key", "apikey", "dsn"}

// IsSensitive reports whether a field, parameter or query key is likely to hold a credential.
func IsSensitive(name string) bool {
	n := strings.ToLower(name)
	for _, s := range sensitive {
		if strings.Contains(n, s) {
			return true
		}
	}
	return false
}

// isSensitiveURLPart adds names that hold credentials in URLs but are ordinary elsewhere.
func isSensitiveURLPart(name string) bool {
	n := strings.ToLower(name)
	return IsSensitive(n) || n == "sig" || n == "key" || n == "code" || n == "otp" || strings.Contains(n, "signature")
}

// Path returns the request path with the values of sensitive chi route parameters
// replaced, so "/reset/{token}" is recorded as "/reset/********". Call it after the
// request has been routed. It needs to run inside a chi router, because that is where
// parameter names come from; elsewhere the path is returned unchanged.
func Path(r *http.Request) string {
	path := r.URL.Path
	rctx := chi.RouteContext(r.Context())
	if rctx == nil {
		return path
	}
	params := rctx.URLParams
	if n := len(params.Keys); n == 0 || params.Keys[n-1] == "*" {
		// A request with the wrong method is refused before chi records its parameters,
		// or after only those of an outer router, but the path still holds the credential.
		other := otherMethodParams(rctx, r)
		params.Keys = append(params.Keys[:n:n], other.Keys...)
		params.Values = append(params.Values[:n:n], other.Values...)
	}
	for i, name := range params.Keys {
		if i >= len(params.Values) || !isSensitiveURLPart(name) || params.Values[i] == "" {
			continue
		}
		path = strings.ReplaceAll(path, params.Values[i], Placeholder)
		// chi matches on the escaped path when there is one.
		if v, err := url.PathUnescape(params.Values[i]); err == nil && v != "" {
			path = strings.ReplaceAll(path, v, Placeholder)
		}
	}
	return path
}

func otherMethodParams(rctx *chi.Context, r *http.Request) chi.RouteParams {
	if rctx.Routes == nil {
		return chi.RouteParams{}
	}
	path := r.URL.RawPath
	if path == "" {
		path = r.URL.Path
	}
	for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		if m == r.Method {
			continue
		}
		if tctx := chi.NewRouteContext(); rctx.Routes.Match(tctx, m, path) {
			return tctx.URLParams
		}
	}
	return chi.RouteParams{}
}

// URL returns u as a string without its password or the values of sensitive query parameters.
func URL(u *url.URL) string {
	if u == nil {
		return ""
	}
	c := *u
	if c.RawQuery != "" {
		pairs := strings.Split(c.RawQuery, "&")
		for i, p := range pairs {
			name, _, _ := strings.Cut(p, "=")
			if n, err := url.QueryUnescape(name); err != nil || isSensitiveURLPart(n) {
				pairs[i] = name + "=" + Placeholder
			}
		}
		c.RawQuery = strings.Join(pairs, "&")
	}
	return c.Redacted()
}

// Error returns err with any URL that net/http put in its message redacted.
func Error(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) {
		return err
	}
	c := *ue
	if u, perr := url.Parse(ue.URL); perr == nil {
		c.URL = URL(u)
	} else {
		c.URL = Placeholder
	}
	return &c
}
