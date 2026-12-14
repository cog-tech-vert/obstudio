package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/signalfx/obstudio/observer/internal/freeaccount"
	"github.com/signalfx/obstudio/observer/internal/store"
)

func newHTTPTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	Register(mux, store.New())
	return httptest.NewServer(mux)
}

func TestHTTPLocalNativeClientDoesNotNeedObserverControlCredentials(t *testing.T) {
	t.Setenv("OBSTUDIO_CONTROL_TOKEN", "obsolete-local-secret")
	mux := http.NewServeMux()
	Register(mux, store.New())
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`

	localRequest := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	localRequest.RemoteAddr = "127.0.0.1:54321"
	localRequest.Header.Set("Content-Type", "application/json")
	localResponse := httptest.NewRecorder()
	mux.ServeHTTP(localResponse, localRequest)
	if localResponse.Code != http.StatusOK {
		t.Fatalf("local MCP status = %d, want %d; body=%s", localResponse.Code, http.StatusOK, localResponse.Body.String())
	}

	crossOriginRequest := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:3000/mcp", strings.NewReader(body))
	crossOriginRequest.RemoteAddr = "127.0.0.1:54321"
	crossOriginRequest.Header.Set("Content-Type", "application/json")
	crossOriginRequest.Header.Set("Origin", "http://127.0.0.1:4000")
	crossOriginResponse := httptest.NewRecorder()
	mux.ServeHTTP(crossOriginResponse, crossOriginRequest)
	if crossOriginResponse.Code != http.StatusForbidden {
		t.Fatalf("cross-origin MCP status = %d, want %d; body=%s", crossOriginResponse.Code, http.StatusForbidden, crossOriginResponse.Body.String())
	}
}

func TestHTTPGetStreamReturnsEventStream(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", got)
	}

	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		t.Fatalf("read first SSE line: %v", err)
	}
	if strings.TrimSpace(line) != ": connected" {
		t.Fatalf("expected initial SSE comment, got %q", line)
	}
}

func TestHTTPInitializeReturnsSessionIDAndSupportsSessionRequests(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	initialize := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-06-18",
		},
	}
	body, _ := json.Marshal(initialize)

	req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new initialize request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("initialize /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	sessionID := resp.Header.Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatalf("expected Mcp-Session-Id header")
	}

	var initResp map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&initResp); err != nil {
		t.Fatalf("decode initialize response: %v", err)
	}
	if initResp["result"] == nil {
		t.Fatalf("expected initialize result")
	}

	toolsList := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	}
	toolsBody, _ := json.Marshal(toolsList)

	req, err = http.NewRequest(http.MethodPost, server.URL+"/mcp", bytes.NewReader(toolsBody))
	if err != nil {
		t.Fatalf("new tools/list request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Session-Id", sessionID)

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("tools/list /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var toolsResp map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&toolsResp); err != nil {
		t.Fatalf("decode tools/list response: %v", err)
	}

	result, ok := toolsResp["result"].(map[string]any)
	if !ok {
		t.Fatalf("expected result object, got %T", toolsResp["result"])
	}
	tools, ok := result["tools"].([]any)
	if !ok || len(tools) == 0 {
		t.Fatalf("expected non-empty tools array")
	}
}

func TestHTTPDeleteTerminatesSession(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	initialize := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-06-18",
		},
	}
	body, _ := json.Marshal(initialize)

	req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new initialize request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("initialize /mcp: %v", err)
	}
	sessionID := resp.Header.Get("Mcp-Session-Id")
	resp.Body.Close()
	if sessionID == "" {
		t.Fatalf("expected Mcp-Session-Id header")
	}

	toolsList := map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/list",
	}
	toolsBody, _ := json.Marshal(toolsList)
	req, err = http.NewRequest(http.MethodDelete, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new delete request: %v", err)
	}
	req.Header.Set("Mcp-Session-Id", sessionID)

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("delete /mcp: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", resp.StatusCode)
	}

	req, err = http.NewRequest(http.MethodPost, server.URL+"/mcp", bytes.NewReader(toolsBody))
	if err != nil {
		t.Fatalf("new tools/list request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Mcp-Session-Id", sessionID)

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("tools/list /mcp after delete: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after deleting session, got %d", resp.StatusCode)
	}
}

func TestHTTPAllowsPostWithoutSessionForExistingClients(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	toolsList := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/list",
	}
	body, _ := json.Marshal(toolsList)

	req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("new tools/list request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("tools/list /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var toolsResp map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&toolsResp); err != nil {
		t.Fatalf("decode tools/list response: %v", err)
	}
	if toolsResp["result"] == nil {
		t.Fatalf("expected tools/list result, got %#v", toolsResp)
	}
}

func TestHTTPOptionsAllowsLocalNativeClient(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, store.New())
	request := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	request.RemoteAddr = "127.0.0.1:54321"
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNoContent)
	}
}

func TestHTTPFreeAccountToolPropagatesCanceledRequestContext(t *testing.T) {
	submitter := &fakeMCPFreeAccountSubmitter{
		err: &freeaccount.Error{
			Code:      freeaccount.ErrorCodeCanceled,
			Message:   "The signup request was canceled before it was sent.",
			RetrySafe: true,
		},
	}
	mux := http.NewServeMux()
	Register(mux, store.New(), submitter)
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"observer_splunk_free_account_create","arguments":{"firstName":"Ada","lastName":"Lovelace","email":"ada@example.com","termsAccepted":true}}}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body)).WithContext(ctx)
	request.RemoteAddr = "127.0.0.1:43123"
	response := httptest.NewRecorder()

	mux.ServeHTTP(response, request)

	if submitter.calls != 1 || !errors.Is(submitter.ctxErr, context.Canceled) {
		t.Fatalf("submitter calls=%d context error=%v, want one canceled call", submitter.calls, submitter.ctxErr)
	}
	if !strings.Contains(response.Body.String(), `request_canceled`) {
		t.Fatalf("response did not return safe canceled result: %s", response.Body.String())
	}
}

func TestHTTPRejectsMalformedJSONWithRPCParseError(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader("{"))
	if err != nil {
		t.Fatalf("new malformed request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post malformed json: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
		t.Fatalf("expected application/json, got %q", got)
	}

	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode parse error response: %v", err)
	}

	errPayload, ok := payload["error"].(map[string]any)
	if !ok {
		t.Fatalf("expected error object, got %#v", payload)
	}
	if code, ok := errPayload["code"].(float64); !ok || code != -32700 {
		t.Fatalf("expected parse error code -32700, got %#v", errPayload["code"])
	}
}

func TestHTTPPreservesLargeNumericRequestID(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	request, err := http.NewRequest(
		http.MethodPost,
		server.URL+"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":9007199254740993,"method":"tools/list"}`),
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("post large-ID request: %v", err)
	}
	defer response.Body.Close()

	var payload struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode large-ID response: %v", err)
	}
	if string(payload.ID) != "9007199254740993" {
		t.Fatalf("response ID = %s, want 9007199254740993", payload.ID)
	}
}

func TestHTTPRejectsInvalidRequestIDTypes(t *testing.T) {
	for name, id := range map[string]string{
		"boolean": "true",
		"object":  `{}`,
		"array":   `[]`,
	} {
		t.Run(name, func(t *testing.T) {
			mux := http.NewServeMux()
			Register(mux, store.New())
			request := httptest.NewRequest(
				http.MethodPost,
				"/mcp",
				strings.NewReader(`{"jsonrpc":"2.0","id":`+id+`,"method":"tools/list"}`),
			)
			request.RemoteAddr = "127.0.0.1:54321"
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, request)

			var payload struct {
				ID    json.RawMessage `json:"id"`
				Error *jsonRPCError   `json:"error"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
				t.Fatalf("unmarshal invalid-ID response %q: %v", response.Body.String(), err)
			}
			if string(payload.ID) != "null" || payload.Error == nil || payload.Error.Code != -32600 {
				t.Fatalf("invalid-ID response = %#v, want null ID and -32600", payload)
			}
		})
	}
}

func TestHTTPDeleteRequiresSessionHeader(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodDelete, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new delete request: %v", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("delete /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", resp.StatusCode)
	}
}

func TestHTTPSameOriginIsAccepted(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Origin", server.URL)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for same origin, got %d", resp.StatusCode)
	}
}

func TestHTTPLocalhostTrailingDotSameOriginIsAccepted(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "http://localhost.:3000/mcp", nil)
	request.RemoteAddr = "127.0.0.1:54321"
	request.Header.Set("Origin", "http://localhost.:3000")
	if !originAllowed(request) {
		t.Fatal("localhost. same-origin MCP request was rejected")
	}
}

func TestHTTPRejectsRemoteOrigins(t *testing.T) {
	server := newHTTPTestServer(t)
	defer server.Close()

	req, err := http.NewRequest(http.MethodGet, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Origin", "https://example.com")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get /mcp: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for remote origin, got %d", resp.StatusCode)
	}
}

type fakeSessionClock struct {
	now time.Time
}

func (c *fakeSessionClock) Now() time.Time { return c.now }

func newClockedHTTPHandler(t *testing.T) (*httpHandler, *fakeSessionClock) {
	t.Helper()
	clock := &fakeSessionClock{now: time.Unix(1_700_000_000, 0)}
	h := newHTTPHandler(NewDispatcher(store.New()))
	h.now = clock.Now
	return h, clock
}

func serveLocalMCP(t *testing.T, handle http.HandlerFunc, method, sessionID, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, "/mcp", strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:43123"
	request.Header.Set("Content-Type", "application/json")
	if sessionID != "" {
		request.Header.Set("Mcp-Session-Id", sessionID)
	}
	response := httptest.NewRecorder()
	handle(response, request)
	return response
}

const (
	initializeRequestBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`
	toolsListRequestBody  = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

func initializeLocalSession(t *testing.T, h *httpHandler) string {
	t.Helper()
	response := serveLocalMCP(t, h.handle, http.MethodPost, "", initializeRequestBody)
	sessionID := response.Header().Get("Mcp-Session-Id")
	if sessionID == "" {
		t.Fatalf("expected Mcp-Session-Id header, got status %d", response.Code)
	}
	return sessionID
}

func TestHTTPIdleSessionExpires(t *testing.T) {
	h, clock := newClockedHTTPHandler(t)
	sessionID := initializeLocalSession(t, h)

	clock.now = clock.now.Add(sessionIdleTimeout + time.Second)

	if response := serveLocalMCP(t, h.handle, http.MethodPost, sessionID, toolsListRequestBody); response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for idle session, got %d", response.Code)
	}
	if len(h.sessions) != 0 {
		t.Fatalf("expected idle session to be forgotten, still tracking %d", len(h.sessions))
	}
	if response := serveLocalMCP(t, h.handleDelete, http.MethodDelete, sessionID, ""); response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting idle session, got %d", response.Code)
	}
}

func TestHTTPSessionActivityExtendsIdleTimeout(t *testing.T) {
	h, clock := newClockedHTTPHandler(t)
	sessionID := initializeLocalSession(t, h)

	for i := 0; i < 3; i++ {
		clock.now = clock.now.Add(sessionIdleTimeout - time.Minute)
		if response := serveLocalMCP(t, h.handle, http.MethodPost, sessionID, toolsListRequestBody); response.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200 for active session, got %d", i, response.Code)
		}
	}
	if response := serveLocalMCP(t, h.handleDelete, http.MethodDelete, sessionID, ""); response.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting active session, got %d", response.Code)
	}
}

func TestHTTPInitializeDropsAbandonedSessions(t *testing.T) {
	h, clock := newClockedHTTPHandler(t)
	for i := 0; i < 5; i++ {
		initializeLocalSession(t, h)
	}
	clock.now = clock.now.Add(sessionIdleTimeout / 2)
	recent := initializeLocalSession(t, h)

	clock.now = clock.now.Add(sessionIdleTimeout/2 + time.Second)
	latest := initializeLocalSession(t, h)

	if len(h.sessions) != 2 {
		t.Fatalf("expected only the 2 non-idle sessions to remain, got %d", len(h.sessions))
	}
	for _, id := range []string{recent, latest} {
		if _, ok := h.sessions[id]; !ok {
			t.Fatalf("expected session %s to remain", id)
		}
	}
}

func TestHTTPOpenStreamKeepsSessionAliveAndClosesWhenSessionEnds(t *testing.T) {
	h, clock := newClockedHTTPHandler(t)
	h.keepAliveInterval = 10 * time.Millisecond
	sessionID := initializeLocalSession(t, h)

	server := httptest.NewServer(http.HandlerFunc(h.handleStream))
	defer server.Close()
	req, err := http.NewRequest(http.MethodGet, server.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new stream request: %v", err)
	}
	req.Header.Set("Mcp-Session-Id", sessionID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 opening stream, got %d", resp.StatusCode)
	}
	reader := bufio.NewReader(resp.Body)
	readKeepAlive := func() {
		t.Helper()
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("read stream: %v", err)
			}
			if line == ": keepalive\n" {
				return
			}
		}
	}

	h.mu.Lock()
	clock.now = clock.now.Add(sessionIdleTimeout - time.Second)
	h.mu.Unlock()
	readKeepAlive()
	h.mu.Lock()
	clock.now = clock.now.Add(sessionIdleTimeout - time.Second)
	h.mu.Unlock()
	readKeepAlive()
	if response := serveLocalMCP(t, h.handle, http.MethodPost, sessionID, toolsListRequestBody); response.Code != http.StatusOK {
		t.Fatalf("expected streamed session to stay alive, got %d", response.Code)
	}

	if response := serveLocalMCP(t, h.handleDelete, http.MethodDelete, sessionID, ""); response.Code != http.StatusNoContent {
		t.Fatalf("expected 204 deleting session, got %d", response.Code)
	}
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, reader)
		done <- err
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("expected stream to close after its session ended")
	}
	if response := serveLocalMCP(t, h.handleStream, http.MethodGet, sessionID, ""); response.Code != http.StatusNotFound {
		t.Fatalf("expected 404 opening stream for ended session, got %d", response.Code)
	}
}
