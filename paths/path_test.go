package paths

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestPathResponse(t *testing.T) {
	t.Parallel()

	path := New().
		SetMethods(http.MethodGet).
		SetPayload([]byte("response payload")).
		SetStatus(http.StatusTeapot).
		SetHeaders(map[string]string{"Content-Type": "text/plain"})
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)

	path.HandleRequest(recorder, req)

	assert.Equal(t, http.StatusTeapot, recorder.Code)
	assert.Equal(t, "response payload", recorder.Body.String())
	assert.Equal(t, "text/plain", recorder.Header().Get("Content-Type"))
	assert.Equal(t, 1, path.Hits())
}

func TestPathOwnsConfigurationInputs(t *testing.T) {
	t.Parallel()

	headers := map[string]string{"X-Test": "original"}
	payload := []byte("payload")
	methods := []string{"get"}
	params := url.Values{"q": {"first", "second"}}
	path := New().
		SetHeaders(headers).
		SetPayload(payload).
		SetMethods(methods...).
		SetParams(params)

	assert.Equal(t, []string{"get"}, methods)
	headers["X-Test"] = "changed"
	payload[0] = 'X'
	methods[0] = "POST"
	params["q"][0] = "changed"
	delete(params, "q")

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/?q=second&q=first", nil)
	path.HandleRequest(recorder, req)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "original", recorder.Header().Get("X-Test"))
	assert.Equal(t, "payload", recorder.Body.String())
}

func TestPathMethods(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		methods []string
		request string
		status  int
	}{
		{name: "no methods", request: http.MethodGet, status: http.StatusForbidden},
		{name: "allowed get", methods: []string{"GET"}, request: http.MethodGet, status: http.StatusOK},
		{name: "allowed put", methods: []string{"GET", "PUT"}, request: http.MethodPut, status: http.StatusOK},
		{name: "disallowed post", methods: []string{"GET", "PUT"}, request: http.MethodPost, status: http.StatusForbidden},
		{name: "disallowed put", methods: []string{"GET"}, request: http.MethodPut, status: http.StatusForbidden},
		{name: "lowercase get", methods: []string{"get", "post", "put"}, request: http.MethodGet, status: http.StatusOK},
		{name: "lowercase post", methods: []string{"get", "post", "put"}, request: http.MethodPost, status: http.StatusOK},
		{name: "lowercase put", methods: []string{"get", "post", "put"}, request: http.MethodPut, status: http.StatusOK},
	}

	for i := range tests {
		test := tests[i]
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := New().SetMethods(test.methods...)
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(test.request, "/", nil)

			path.HandleRequest(recorder, req)

			assert.Equal(t, test.status, recorder.Code)
		})
	}
}

func TestPathReplacesMethods(t *testing.T) {
	t.Parallel()

	path := New().SetMethods(http.MethodPost)
	path.SetMethods("get")

	get := httptest.NewRecorder()
	path.HandleRequest(get, httptest.NewRequest(http.MethodGet, "/", nil))
	post := httptest.NewRecorder()
	path.HandleRequest(post, httptest.NewRequest(http.MethodPost, "/", nil))

	assert.Equal(t, http.StatusOK, get.Code)
	assert.Equal(t, http.StatusForbidden, post.Code)
}

func TestPathQueryValues(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		params url.Values
		query  string
		status int
	}{
		{name: "reordered values", params: url.Values{"q": {"ab", "c"}}, query: "q=c&q=ab", status: http.StatusOK},
		{name: "duplicate values", params: url.Values{"q": {"a", "a", "b"}}, query: "q=a&q=b&q=a", status: http.StatusOK},
		{name: "duplicate count differs", params: url.Values{"q": {"a", "a", "b"}}, query: "q=a&q=b&q=b", status: http.StatusForbidden},
		{name: "missing duplicate", params: url.Values{"q": {"a", "a"}}, query: "q=a", status: http.StatusForbidden},
		{name: "concatenation collision", params: url.Values{"q": {"ab", "c"}}, query: "q=a&q=bc", status: http.StatusForbidden},
		{name: "missing parameter", params: url.Values{"q": {"a"}}, query: "other=a", status: http.StatusForbidden},
		{name: "mismatched value", params: url.Values{"q": {"a"}}, query: "q=b", status: http.StatusForbidden},
		{name: "extra parameter", params: url.Values{"q": {"a"}}, query: "q=a&other=b", status: http.StatusOK},
	}

	for i := range tests {
		test := tests[i]
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := New().SetMethods(http.MethodGet).SetParams(test.params)
			recorder := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/?"+test.query, nil)

			path.HandleRequest(recorder, req)

			assert.Equal(t, test.status, recorder.Code)
		})
	}
}

func TestBlockedResponseDoesNotBlockConfiguration(t *testing.T) {
	t.Parallel()

	path := New().SetMethods(http.MethodGet)
	writer := &blockingWriter{
		header:  make(http.Header),
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	done := make(chan struct{})
	var configured chan struct{}

	go func() {
		defer close(done)
		path.HandleRequest(writer, httptest.NewRequest(http.MethodGet, "/", nil))
	}()
	defer func() {
		close(writer.release)
		<-done
		if configured != nil {
			<-configured
		}
	}()

	select {
	case <-writer.started:
	case <-time.After(5 * time.Second):
		t.Error("response write did not start")
		return
	}

	configured = make(chan struct{})
	go func() {
		path.SetStatus(http.StatusAccepted)
		close(configured)
	}()

	select {
	case <-configured:
	case <-time.After(5 * time.Second):
		t.Error("path configuration blocked while writing a response")
	}
}

type blockingWriter struct {
	header  http.Header
	started chan struct{}
	release chan struct{}
}

func (writer *blockingWriter) Header() http.Header {
	return writer.header
}

func (writer *blockingWriter) WriteHeader(int) {
	close(writer.started)
	<-writer.release
}

func (*blockingWriter) Write(payload []byte) (int, error) {
	return len(payload), nil
}

func TestPathPreservesNilAndEmptyPayloads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload []byte
		wantNil bool
	}{
		{name: "nil", payload: nil, wantNil: true},
		{name: "empty", payload: []byte{}, wantNil: false},
	}

	for i := range tests {
		test := tests[i]
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := New().SetMethods(http.MethodGet).SetPayload(test.payload)
			writer := &payloadWriter{header: make(http.Header)}
			path.HandleRequest(writer, httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Equal(t, test.wantNil, writer.nilPayload)
		})
	}
}

func TestConcurrentInputMutationAndHandling(t *testing.T) {
	t.Parallel()

	headers := map[string]string{"X-Test": "original"}
	payload := []byte("payload")
	methods := []string{"get"}
	params := url.Values{"q": {"value"}}
	path := New().
		SetHeaders(headers).
		SetPayload(payload).
		SetMethods(methods...).
		SetParams(params)

	start := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		<-start
		for i := 0; i < 200; i++ {
			headers["X-Test"] = "changed"
			payload[0] = 'X'
			methods[0] = "POST"
			params["q"][0] = "changed"
		}
	}()
	defer func() { <-done }()
	close(start)

	for i := 0; i < 200; i++ {
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/?q=value", nil)
		path.HandleRequest(recorder, req)

		assert.Equal(t, http.StatusOK, recorder.Code)
		assert.Equal(t, "original", recorder.Header().Get("X-Test"))
		assert.Equal(t, "payload", recorder.Body.String())
	}
}

type payloadWriter struct {
	header     http.Header
	nilPayload bool
}

func (writer *payloadWriter) Header() http.Header {
	return writer.header
}

func (*payloadWriter) WriteHeader(int) {}

func (writer *payloadWriter) Write(payload []byte) (int, error) {
	writer.nilPayload = payload == nil
	return len(payload), nil
}
