package paths

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
	assert.Equal(t, 1, path.Hits)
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
