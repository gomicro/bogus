// Package bogus provides configurable HTTP servers for tests.
// Configuration inputs and recorded requests are copied to isolate callers
// from concurrent server operations.
package bogus

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"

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

// Bogus records requests to a configurable HTTP test server. Do not copy a
// Bogus after its first use.
type Bogus struct {
	server *httptest.Server

	// mu protects hits, paths, and hitRecords.
	mu         sync.RWMutex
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
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.paths[path]; !ok {
		b.paths[path] = paths.New()
	}

	return b.paths[path]
}

// Close shuts down the server and waits for outstanding requests.
func (b *Bogus) Close() {
	b.server.Close()
}

// HandlePaths records and routes requests, returning 400 on body read failure or
// 404 for an unknown path.
func (b *Bogus) HandlePaths(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.hits++
	b.mu.Unlock()

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	requestBody := make([]byte, len(bodyBytes))
	copy(requestBody, bodyBytes)
	r.Body = io.NopCloser(bytes.NewBuffer(requestBody))

	b.mu.Lock()
	b.hitRecords = append(b.hitRecords, HitRecord{
		Verb:   r.Method,
		Path:   r.URL.Path,
		Query:  r.URL.Query(),
		Body:   bodyBytes,
		Header: r.Header.Clone(),
	})

	path, ok := b.paths[r.URL.Path]
	b.mu.Unlock()

	if !ok {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte("Not Found")) //nolint:errcheck // A failed write cannot be recovered after sending headers.
		return
	}

	path.HandleRequest(w, r)
}

// Hits counts all requests, including those with body read failures or unknown paths.
func (b *Bogus) Hits() int {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.hits
}

// HitRecords returns independent snapshots of recorded requests.
func (b *Bogus) HitRecords() []HitRecord {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if b.hitRecords == nil {
		return nil
	}

	records := make([]HitRecord, len(b.hitRecords))
	for i := range b.hitRecords {
		record := b.hitRecords[i]
		records[i] = record

		if record.Body != nil {
			records[i].Body = make([]byte, len(record.Body))
			copy(records[i].Body, record.Body)
		}

		if record.Query != nil {
			records[i].Query = make(url.Values, len(record.Query))
			for key, values := range record.Query {
				if values == nil {
					records[i].Query[key] = nil
					continue
				}

				copied := make([]string, len(values))
				copy(copied, values)
				records[i].Query[key] = copied
			}
		}

		records[i].Header = record.Header.Clone()
	}

	return records
}

// HostPort returns the listening host and port as strings.
func (b *Bogus) HostPort() (string, string) {
	h, p, _ := net.SplitHostPort(b.server.URL[7:])
	return h, p
}
