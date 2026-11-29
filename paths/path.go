// Package paths configures and handles endpoints on a bogus HTTP test server.
// Callers must not mutate supplied configuration concurrently with path operations.
package paths

import (
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// Path configures an endpoint's request matching and response. Do not copy a Path
// after its first use.
type Path struct {
	// mu protects hits and the response and matching configuration.
	mu      sync.RWMutex
	hits    int
	headers map[string]string
	payload []byte
	status  int
	methods []string
	params  url.Values
}

// New creates a path with status 200 and no allowed methods.
func New() *Path {
	return &Path{
		status: http.StatusOK,
	}
}

// SetHeaders replaces the headers applied to responses from this path.
func (p *Path) SetHeaders(headers map[string]string) *Path {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.headers = headers
	return p
}

// SetPayload replaces the response body for matching requests.
func (p *Path) SetPayload(payload []byte) *Path {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.payload = payload
	return p
}

// SetStatus replaces the HTTP status for matching requests.
func (p *Path) SetStatus(status int) *Path {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.status = status
	return p
}

// SetMethods replaces allowed methods, normalizing the input slice in place.
// Do not pass the same slice to concurrent calls.
func (p *Path) SetMethods(methods ...string) *Path {
	p.mu.Lock()
	defer p.mu.Unlock()

	for i, m := range methods {
		methods[i] = strings.ToUpper(m)
	}

	p.methods = methods
	return p
}

// SetParams replaces the required query parameters. Values match without regard
// to order, but duplicate counts must match.
func (p *Path) SetParams(params url.Values) *Path {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.params = params
	return p
}

// Hits counts requests matching the configured method and query parameters.
func (p *Path) Hits() int {
	p.mu.RLock()
	defer p.mu.RUnlock()

	return p.hits
}

// HandleRequest rejects unmatched methods or query parameters with status 403.
func (p *Path) HandleRequest(w http.ResponseWriter, r *http.Request) {
	var query url.Values
	if r.URL != nil {
		query = r.URL.Query()
	}

	p.mu.Lock()
	headers := make(map[string]string, len(p.headers))
	for header, value := range p.headers {
		headers[header] = value
	}

	payload := []byte("")
	status := http.StatusForbidden
	if (r.URL == nil || p.matchesParams(query)) && p.hasMethod(r.Method) {
		p.hits++
		status = p.status
		payload = nil
		if p.payload != nil {
			payload = make([]byte, len(p.payload))
			copy(payload, p.payload)
		}
	}
	p.mu.Unlock()

	for header, value := range headers {
		w.Header().Set(header, value)
	}
	w.WriteHeader(status)
	w.Write(payload) //nolint:errcheck // A failed write cannot be recovered after sending headers.
}

// matchesParams requires p.mu to be held.
func (p *Path) matchesParams(query url.Values) bool {
	for param, expected := range p.params {
		actual, ok := query[param]
		if !ok || !sameValues(actual, expected) {
			return false
		}
	}

	return true
}

func sameValues(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}

	counts := make(map[string]int, len(expected))
	for i := range expected {
		counts[expected[i]]++
	}
	for i := range actual {
		if counts[actual[i]] == 0 {
			return false
		}
		counts[actual[i]]--
	}

	return true
}

// hasMethod requires p.mu to be held.
func (p *Path) hasMethod(method string) bool {
	method = strings.ToUpper(method)

	if len(p.methods) != 0 {
		for _, m := range p.methods {
			if m == method {
				return true
			}
		}
	}

	return false
}
