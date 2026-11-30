// SPDX-FileCopyrightText: 2026 Authelia
//
// SPDX-License-Identifier: Apache-2.0

package middlewares

import (
	"context"
	"net/http"
	"strconv"
	"sync"

	"github.com/authelia/authelia/v4/internal/headers"
)

type requestStateKey struct{}

type requestState struct {
	mu           sync.RWMutex
	values       map[string]any
	bodyTooLarge bool
}

func requestStateFrom(r *http.Request) (state *requestState, ok bool) {
	state, ok = r.Context().Value(requestStateKey{}).(*requestState)

	return state, ok
}

func (s *requestState) setBodyTooLarge() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.bodyTooLarge = true
}

func (s *requestState) isBodyTooLarge() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.bodyTooLarge
}

func isRequestBodyTooLarge(r *http.Request) bool {
	state, ok := requestStateFrom(r)

	return ok && state.isBodyTooLarge()
}

var hopByHopHeaders = []string{
	headers.Connection,
	headers.KeepAlive,
	headers.TransferEncoding,
	headers.Upgrade,
	headers.ProxyConnection,
}

// Response is a buffered [http.ResponseWriter] which holds the status code, headers and body until Flush is called.
type Response struct {
	header http.Header
	status int
	body   []byte
}

// NewResponse creates a new empty Response.
func NewResponse() *Response {
	return &Response{header: http.Header{}}
}

// Header returns the header map that will be sent by Flush.
func (r *Response) Header() http.Header {
	return r.header
}

// WriteHeader sets the status code. Because the response is buffered, calling it more than once is permitted and the
// last call wins.
func (r *Response) WriteHeader(status int) {
	r.status = status
}

// Write appends to the body, implying a 200 status code if none has been set.
func (r *Response) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}

	r.body = append(r.body, b...)

	return len(b), nil
}

// StatusCode returns the status code, which is 200 when unset.
func (r *Response) StatusCode() int {
	if r.status == 0 {
		return http.StatusOK
	}

	return r.status
}

// SetStatusCode sets the status code.
func (r *Response) SetStatusCode(status int) {
	r.status = status
}

// Body returns the buffered body.
func (r *Response) Body() []byte {
	return r.body
}

// SetBody replaces the buffered body, removing any Content-Length header. The slice is not copied, but its capacity is
// clipped so later writes never modify memory beyond its length.
func (r *Response) SetBody(b []byte) {
	r.header.Del(headers.ContentLength)
	r.body = b[:len(b):len(b)]
}

// SetBodyString replaces the buffered body with the string, removing any Content-Length header.
func (r *Response) SetBodyString(s string) {
	r.header.Del(headers.ContentLength)
	r.body = []byte(s)
}

// ResetBody empties the buffered body, removing any Content-Length header.
func (r *Response) ResetBody() {
	r.header.Del(headers.ContentLength)
	r.body = nil
}

// Reset clears the status code, headers and body.
func (r *Response) Reset() {
	r.status = 0
	r.header = http.Header{}
	r.body = nil
}

// Flush writes the buffered response to w. Hop-by-hop headers are not copied. Content-Length is set to the length of
// the body unless it was explicitly set. The body is omitted when head is true, or the status code does not permit one.
func (r *Response) Flush(w http.ResponseWriter, head bool) error {
	status := r.StatusCode()
	dst := w.Header()

	for k, v := range r.header {
		dst[k] = append([]string(nil), v...)
	}

	for _, name := range hopByHopHeaders {
		dst.Del(name)
	}

	noBody := status < http.StatusOK || status == http.StatusNoContent || status == http.StatusNotModified

	if noBody {
		dst.Del(headers.ContentLength)
		w.WriteHeader(status)

		return nil
	}

	if dst.Get(headers.ContentLength) == "" {
		dst.Set(headers.ContentLength, strconv.Itoa(len(r.body)))
	}

	w.WriteHeader(status)

	if head || len(r.body) == 0 {
		return nil
	}

	_, err := w.Write(r.body)

	return err
}

// ResponseFromWriter returns the buffered Response if w is one.
func ResponseFromWriter(w http.ResponseWriter) (resp *Response, ok bool) {
	resp, ok = w.(*Response)

	return resp, ok
}

// WithRequestState returns r with a mutable user value store attached to its context if it does not already have one.
func WithRequestState(r *http.Request) *http.Request {
	if _, ok := requestStateFrom(r); ok {
		return r
	}

	return r.WithContext(context.WithValue(r.Context(), requestStateKey{}, &requestState{values: map[string]any{}}))
}

// UserValue returns the request scoped value for the key, or nil if it is not set or the request has no state.
func UserValue(r *http.Request, key string) any {
	state, ok := requestStateFrom(r)
	if !ok {
		return nil
	}

	state.mu.RLock()
	defer state.mu.RUnlock()

	return state.values[key]
}

// SetUserValue sets a request scoped value. It is a no-op if the request has no state.
func SetUserValue(r *http.Request, key string, value any) {
	state, ok := requestStateFrom(r)
	if !ok {
		return
	}

	state.mu.Lock()
	defer state.mu.Unlock()

	state.values[key] = value
}

// Buffer is a middleware which buffers the response of next and attaches request scoped values, flushing the response
// once next returns.
func Buffer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resp := NewResponse()

		next.ServeHTTP(resp, WithRequestState(r))

		_ = resp.Flush(w, r.Method == http.MethodHead)
	})
}
