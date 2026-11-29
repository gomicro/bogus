// Package paths configures and handles endpoints on a bogus HTTP test server.
package paths

import (
	"net/http"
	"net/url"
	"strings"
)

// Path configures an endpoint's request matching and response.
type Path struct {
	// Hits counts requests that match the configured method and query parameters.
	Hits    int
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
	p.headers = headers
	return p
}

// SetPayload replaces the response body for matching requests.
func (p *Path) SetPayload(payload []byte) *Path {
	p.payload = payload
	return p
}

// SetStatus replaces the HTTP status for matching requests.
func (p *Path) SetStatus(status int) *Path {
	p.status = status
	return p
}

// SetMethods replaces allowed methods, normalizing the input slice to uppercase.
func (p *Path) SetMethods(methods ...string) *Path {
	for i, m := range methods {
		methods[i] = strings.ToUpper(m)
	}

	p.methods = methods
	return p
}

// SetParams replaces the required query parameters for matching requests.
func (p *Path) SetParams(params url.Values) *Path {
	p.params = params
	return p
}

// HandleRequest rejects unmatched methods or query parameters with status 403.
func (p *Path) HandleRequest(w http.ResponseWriter, r *http.Request) {
	payload := []byte("")
	status := http.StatusForbidden

	for header, value := range p.headers {
		w.Header().Set(header, value)
	}

	if r.URL != nil {
		vars := r.URL.Query()
		for param, value := range p.params {
			passed, ok := vars[param]
			if !ok {
				w.WriteHeader(status)
				w.Write(payload) //nolint:errcheck // A failed write cannot be recovered after sending headers.
				return
			}

			if strings.Join(passed, "") != strings.Join(value, "") {
				w.WriteHeader(status)
				w.Write(payload) //nolint:errcheck // A failed write cannot be recovered after sending headers.
				return
			}
		}
	}

	if p.hasMethod(r.Method) {
		p.Hits++
		w.WriteHeader(p.status)
		w.Write(p.payload) //nolint:errcheck // A failed write cannot be recovered after sending headers.
		return
	}

	w.WriteHeader(status)
	w.Write(payload) //nolint:errcheck // A failed write cannot be recovered after sending headers.
}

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
