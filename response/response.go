// Package response provides generic HTTP JSON response helpers using Go generics.
package response

import (
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/dhawalhost/gokit/middleware"
	"github.com/dhawalhost/gokit/pagination"
)

// Response is a generic success envelope.
type Response[T any] struct {
	Success   bool   `json:"success"`
	Data      T      `json:"data"`
	Message   string `json:"message,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// PaginatedResponse is a generic paginated success envelope.
type PaginatedResponse[T any] struct {
	Success    bool       `json:"success"`
	Data       []T        `json:"data"`
	Pagination Pagination `json:"pagination"`
	RequestID  string     `json:"request_id,omitempty"`
}

// Pagination holds paging metadata. It is aliased to pagination.Pagination for seamless interoperability.
type Pagination = pagination.Pagination

// orEmpty turns a nil slice into an empty one, so that clients always receive a list.
func orEmpty[T any](data T) T {
	if v := reflect.ValueOf(&data).Elem(); v.Kind() == reflect.Slice && v.IsNil() {
		v.Set(reflect.MakeSlice(v.Type(), 0, 0))
	}
	return data
}

func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// JSON writes a generic JSON response. The data field is always present: an empty or
// nil list is written as [], and nil as null.
func JSON[T any](w http.ResponseWriter, r *http.Request, status int, data T) {
	write(w, status, Response[T]{
		Success:   status < 400,
		Data:      orEmpty(data),
		RequestID: middleware.RequestIDFromContext(r.Context()),
	})
}

// Ok writes a 200 JSON response.
func Ok[T any](w http.ResponseWriter, r *http.Request, data T) {
	JSON[T](w, r, http.StatusOK, data)
}

// Created writes a 201 JSON response.
func Created[T any](w http.ResponseWriter, r *http.Request, data T) {
	JSON[T](w, r, http.StatusCreated, data)
}

// NoContent writes a 204 response with no body.
func NoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// Paginated writes a paginated 200 JSON response.
func Paginated[T any](w http.ResponseWriter, r *http.Request, data []T, p Pagination) {
	write(w, http.StatusOK, PaginatedResponse[T]{
		Success:    true,
		Data:       orEmpty(data),
		Pagination: p,
		RequestID:  middleware.RequestIDFromContext(r.Context()),
	})
}
