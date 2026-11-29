package bogus

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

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

func TestHitRecordsReturnsSliceSnapshot(t *testing.T) {
	t.Parallel()

	server, address := newTestServer(t)
	request(t, http.MethodGet, address, nil)

	records := server.HitRecords()
	if !assert.Len(t, records, 1) {
		return
	}
	records[0] = HitRecord{Path: "/changed"}

	assert.Equal(t, "/", server.HitRecords()[0].Path)
}

func TestHitRecordsOwnsRequestAndSnapshotData(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t)
	body := []byte("payload")
	req := httptest.NewRequest(http.MethodPost, "/?q=first&q=second", bytes.NewReader(body))
	req.Header = http.Header{
		"X-Test":  {"first", "second"},
		"X-Empty": {},
		"X-Nil":   nil,
	}
	server.HandlePaths(httptest.NewRecorder(), req)

	body[0] = 'X'
	req.Header["X-Test"][0] = "changed source"
	records := server.HitRecords()
	if !assert.Len(t, records, 1) {
		return
	}

	assert.Equal(t, []string{"first", "second"}, records[0].Header["X-Test"])
	assert.Equal(t, "payload", string(records[0].Body))
	assert.Nil(t, records[0].Header["X-Nil"])
	assert.NotNil(t, records[0].Header["X-Empty"])

	records[0].Body[0] = 'X'
	records[0].Query["q"][0] = "changed query"
	delete(records[0].Query, "q")
	records[0].Query["added"] = []string{"value"}
	records[0].Header["X-Test"][0] = "changed header"
	delete(records[0].Header, "X-Nil")

	next := server.HitRecords()
	if !assert.Len(t, next, 1) {
		return
	}

	assert.Equal(t, "payload", string(next[0].Body))
	assert.Equal(t, []string{"first", "second"}, next[0].Query["q"])
	assert.NotContains(t, next[0].Query, "added")
	assert.Equal(t, []string{"first", "second"}, next[0].Header["X-Test"])
	assert.Contains(t, next[0].Header, "X-Nil")
	assert.Nil(t, next[0].Header["X-Nil"])
	assert.NotNil(t, next[0].Header["X-Empty"])
}

func TestHitRecordsOwnsReplacedRequestBody(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString("payload"))
	server.HandlePaths(httptest.NewRecorder(), req)

	body, ok := req.Body.(io.WriterTo)
	if !assert.True(t, ok) {
		return
	}
	_, err := body.WriteTo(mutatingWriter{})
	if !assert.NoError(t, err) {
		return
	}

	records := server.HitRecords()
	if !assert.Len(t, records, 1) {
		return
	}
	assert.Equal(t, "payload", string(records[0].Body))
}

type mutatingWriter struct{}

func (mutatingWriter) Write(payload []byte) (int, error) {
	if len(payload) > 0 {
		payload[0] = 'X' //nolint:staticcheck // Deliberately test isolation from a mutating writer.
	}
	return len(payload), nil
}

func TestRequestBodyReadFailure(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t)
	path := server.AddPath("/").SetMethods(http.MethodPost)
	req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(failingBody{}))
	recorder := httptest.NewRecorder()

	server.HandlePaths(recorder, req)

	assert.Equal(t, http.StatusBadRequest, recorder.Code)
	assert.Equal(t, 1, server.Hits())
	assert.Empty(t, server.HitRecords())
	assert.Equal(t, 0, path.Hits())
}

func TestConcurrentRequestsAndAccess(t *testing.T) {
	t.Parallel()

	const requests = 40
	server, address := newTestServer(t)
	path := server.AddPath("/").
		SetMethods(http.MethodGet).
		SetParams(url.Values{"q": {"value"}})
	client := &http.Client{}
	start := make(chan struct{})
	errs := make(chan error, requests)
	var wg sync.WaitGroup

	wg.Add(requests + 1)
	for i := 0; i < requests; i++ {
		go func() {
			defer wg.Done()
			<-start

			resp, err := client.Get(address + "?q=value")
			if err != nil {
				errs <- err
				return
			}

			err = resp.Body.Close()
			if err != nil {
				errs <- err
				return
			}

			if resp.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("unexpected status: %d", resp.StatusCode)
				return
			}

			hits := server.Hits()
			records := server.HitRecords()
			pathHits := path.Hits()
			if hits > requests || len(records) > requests || pathHits > requests {
				errs <- errors.New("request count exceeded the number of requests")
				return
			}

			if server.AddPath("/") != path {
				errs <- errors.New("path configuration was not reused")
			}
		}()
	}

	go func() {
		defer wg.Done()
		<-start

		for i := 0; i < requests; i++ {
			server.AddPath(fmt.Sprintf("/other/%d", i))
			path.SetMethods(http.MethodGet)
			path.SetParams(url.Values{"q": {"value"}})
			path.SetHeaders(map[string]string{"X-Test": "value"})
			path.SetPayload([]byte("payload"))
			path.SetStatus(http.StatusOK)
		}
	}()

	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		assert.NoError(t, err)
	}
	assert.Equal(t, requests, server.Hits())
	assert.Len(t, server.HitRecords(), requests)
	assert.Equal(t, requests, path.Hits())
}

func TestBlockedBodyReadDoesNotBlockServerState(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t)
	body := &blockingBody{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	req := httptest.NewRequest(http.MethodPost, "/", io.NopCloser(body))
	done := make(chan struct{})
	var accessed chan struct{}

	go func() {
		defer close(done)
		server.HandlePaths(httptest.NewRecorder(), req)
	}()
	defer func() {
		close(body.release)
		<-done
		if accessed != nil {
			<-accessed
		}
	}()

	select {
	case <-body.started:
	case <-time.After(5 * time.Second):
		t.Error("body read did not start")
		return
	}

	accessed = make(chan struct{})
	go func() {
		server.AddPath("/other")
		close(accessed)
	}()

	select {
	case <-accessed:
	case <-time.After(5 * time.Second):
		t.Error("server state blocked while reading a request body")
	}
}

type failingBody struct{}

func (failingBody) Read(buf []byte) (int, error) {
	n := copy(buf, "partial")
	return n, errors.New("body read failure")
}

type blockingBody struct {
	started chan struct{}
	release chan struct{}
}

func (body *blockingBody) Read([]byte) (int, error) {
	close(body.started)
	<-body.release
	return 0, io.EOF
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

func TestHitRecordsPreservesNilHeaderAndEmptyBody(t *testing.T) {
	t.Parallel()

	server, _ := newTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header = nil
	server.HandlePaths(httptest.NewRecorder(), req)

	records := server.HitRecords()
	if !assert.Len(t, records, 1) {
		return
	}

	assert.Nil(t, records[0].Header)
	assert.NotNil(t, records[0].Body)
	assert.Empty(t, records[0].Body)
	assert.NotNil(t, records[0].Query)
}

func TestConcurrentRecordSnapshots(t *testing.T) {
	t.Parallel()

	const workers = 4
	const iterations = 50
	server, _ := newTestServer(t)
	server.AddPath("/").SetMethods(http.MethodPost)

	seed := httptest.NewRequest(http.MethodPost, "/?q=value", bytes.NewBufferString("payload"))
	seed.Header.Set("X-Test", "original")
	server.HandlePaths(httptest.NewRecorder(), seed)

	start := make(chan struct{})
	errs := make(chan error, workers+1)
	var wg sync.WaitGroup
	wg.Add(workers + 1)

	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < iterations; i++ {
			req := httptest.NewRequest(http.MethodPost, "/?q=value", bytes.NewBufferString("payload"))
			req.Header.Set("X-Test", "original")
			recorder := httptest.NewRecorder()
			server.HandlePaths(recorder, req)
			if recorder.Code != http.StatusOK {
				errs <- fmt.Errorf("unexpected status: %d", recorder.Code)
				return
			}
		}
	}()

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < iterations; j++ {
				records := server.HitRecords()
				if len(records) == 0 || len(records[0].Body) == 0 ||
					len(records[0].Query["q"]) == 0 || len(records[0].Header["X-Test"]) == 0 {
					errs <- errors.New("record snapshot is missing expected data")
					return
				}

				records[0].Body[0] = 'X'
				records[0].Query["q"][0] = "changed"
				records[0].Header["X-Test"][0] = "changed"
			}
		}()
	}

	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		assert.NoError(t, err)
	}
	records := server.HitRecords()
	if !assert.Len(t, records, iterations+1) {
		return
	}

	assert.Equal(t, "payload", string(records[0].Body))
	assert.Equal(t, "value", records[0].Query.Get("q"))
	assert.Equal(t, "original", records[0].Header.Get("X-Test"))
}
