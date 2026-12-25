// Package testhttp serves CLI tests without opening a TCP listener.
package testhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// NewServer redirects the default client transport for a serial test.
// Like t.Setenv, this helper must not be used in parallel tests.
func NewServer(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	s := httptest.NewTestServer(t, h)
	s.URL = "http://example.com"
	previous := http.DefaultTransport
	http.DefaultTransport = s.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	return s
}
