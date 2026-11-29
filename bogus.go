// Package bogus provides configurable HTTP servers for tests.
// Server configuration and recorded requests are not safe for concurrent access.
package bogus

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"

	"github.com/gomicro/bogus/paths"
)

// HitRecord contains the method, path, query, body, and headers of a request.
type HitRecord struct {
	// Verb is the HTTP request method.
	Verb   string
	Path   string
	Query  url.Values
	Body   []byte
	Header http.Header
}

// Bogus records requests to a configurable HTTP test server.
type Bogus struct {
	server     *httptest.Server
	hits       int
	paths      map[string]*paths.Path
	hitRecords []HitRecord
}

// New starts an HTTP test server.
func New() *Bogus {
	b := &Bogus{
		paths: map[string]*paths.Path{},
	}
	b.server = httptest.NewServer(http.HandlerFunc(b.HandlePaths))

	return b
}

// AddPath configures an endpoint, returning its existing configuration if present.
func (b *Bogus) AddPath(path string) *paths.Path {
	if _, ok := b.paths[path]; !ok {
		b.paths[path] = paths.New()
	}

	return b.paths[path]
}

// Close shuts down the server and waits for outstanding requests.
func (b *Bogus) Close() {
	b.server.Close()
}

// HandlePaths records the request and routes it by path, returning 404 if unknown.
func (b *Bogus) HandlePaths(w http.ResponseWriter, r *http.Request) {
	b.hits++

	bodyBytes, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))

	b.hitRecords = append(b.hitRecords, HitRecord{
		Verb:   r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.Query(),
		Body:   bodyBytes,
		Header: r.Header,
	})

	path, ok := b.paths[r.URL.Path]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("Not Found")) //nolint:errcheck // A failed write cannot be recovered after sending headers.
		return
	}

	path.HandleRequest(w, r)
}

// Hits counts all requests, including those to unknown paths.
func (b *Bogus) Hits() int {
	return b.hits
}

// HitRecords returns the underlying slice of recorded requests.
func (b *Bogus) HitRecords() []HitRecord {
	return b.hitRecords
}

// HostPort returns the listening host and port as strings.
func (b *Bogus) HostPort() (string, string) {
	h, p, _ := net.SplitHostPort(b.server.URL[7:])
	return h, p
}
