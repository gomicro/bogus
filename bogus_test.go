package bogus

import (
	"bytes"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHostPort(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t)
	host, port := server.HostPort()

	assert.Equal(t, "127.0.0.1", host)
	assert.NotEmpty(t, port)
}

func TestHits(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	request(t, http.MethodGet, address, nil)

	assert.Equal(t, 1, server.Hits())
}

func TestHitRecords(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	request(t, http.MethodGet, address, nil)
	request(t, http.MethodPost, address+"/foo/bar", bytes.NewBufferString("post body"))

	req, err := http.NewRequest(http.MethodPut, address+"/foo/bar/cool?foo=bar&baz=fiz", bytes.NewBufferString("put body"))
	if !assert.NoError(t, err) {
		return
	}
	req.Header.Set("X-CustomHeader01", "custom value 01")
	sendRequest(t, req)

	records := server.HitRecords()
	if !assert.Len(t, records, 3) {
		return
	}

	assert.Equal(t, http.MethodGet, records[0].Verb)
	assert.Equal(t, "/", records[0].Path)
	assert.Empty(t, records[0].Query)
	assert.Empty(t, records[0].Body)

	assert.Equal(t, http.MethodPost, records[1].Verb)
	assert.Equal(t, "/foo/bar", records[1].Path)
	assert.Empty(t, records[1].Query)
	assert.Equal(t, "post body", string(records[1].Body))

	assert.Equal(t, http.MethodPut, records[2].Verb)
	assert.Equal(t, "/foo/bar/cool", records[2].Path)
	assert.Equal(t, url.Values{"foo": {"bar"}, "baz": {"fiz"}}, records[2].Query)
	assert.Equal(t, "put body", string(records[2].Body))
	assert.Equal(t, "custom value 01", records[2].Header.Get("X-CustomHeader01"))
}

func TestAddPath(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	path := server.AddPath("/")
	path.SetMethods(http.MethodGet).
		SetPayload([]byte("some other payload")).
		SetStatus(http.StatusOK)

	resp := request(t, http.MethodGet, address, nil)

	assert.Same(t, path, server.AddPath("/"))
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, 1, server.Hits())
}

func TestQueryParams(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	server.AddPath("/").
		SetMethods(http.MethodGet).
		SetParams(url.Values{"q": {"value"}}).
		SetPayload([]byte("some other payload")).
		SetStatus(http.StatusOK)

	resp := request(t, http.MethodGet, address+"?q=value", nil)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, 1, server.Hits())
}

func TestDistinctPathPayloads(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	server.AddPath("/").SetMethods(http.MethodGet).SetPayload([]byte("first payload"))
	server.AddPath("/foo/bar").SetMethods(http.MethodGet).SetPayload([]byte("second payload"))

	first := request(t, http.MethodGet, address, nil)
	firstBody, err := io.ReadAll(first.Body)
	if !assert.NoError(t, err) {
		return
	}

	second := request(t, http.MethodGet, address+"/foo/bar", nil)
	secondBody, err := io.ReadAll(second.Body)
	if !assert.NoError(t, err) {
		return
	}

	assert.Equal(t, "first payload", string(firstBody))
	assert.Equal(t, "second payload", string(secondBody))
	assert.Equal(t, 2, server.Hits())
}

func TestUnknownPath(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	server.AddPath("/foo/bar").SetPayload([]byte("configured payload"))

	resp := request(t, http.MethodGet, address+"/foo/bar/baz", nil)
	body, err := io.ReadAll(resp.Body)
	if !assert.NoError(t, err) {
		return
	}

	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
	assert.Equal(t, "Not Found", string(body))
}

func TestDistinctPathHeaders(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	server.AddPath("/").SetMethods(http.MethodGet).SetHeaders(map[string]string{"Content-Type": "text/plain"})
	server.AddPath("/foo/bar").SetMethods(http.MethodGet).SetHeaders(map[string]string{"Content-Type": "application/json"})

	first := request(t, http.MethodGet, address, nil)
	second := request(t, http.MethodGet, address+"/foo/bar", nil)

	assert.Equal(t, "text/plain", first.Header.Get("Content-Type"))
	assert.Equal(t, "application/json", second.Header.Get("Content-Type"))
}

func newTestServer(t *testing.T) (*Bogus, string) {
	t.Helper()

	server := New()
	t.Cleanup(server.Close)
	host, port := server.HostPort()
	address := "http://" + net.JoinHostPort(host, port)

	return server, address
}

func request(t *testing.T, method, address string, body io.Reader) *http.Response {
	t.Helper()

	req, err := http.NewRequest(method, address, body)
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	resp := sendRequest(t, req)
	return resp
}

func sendRequest(t *testing.T, req *http.Request) *http.Response {
	t.Helper()

	client := &http.Client{}
	resp, err := client.Do(req)
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	t.Cleanup(func() {
		err := resp.Body.Close()
		assert.NoError(t, err)
	})

	return resp
}
