package mcphttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gpet/internal/contracts"
	"gpet/internal/settings"
)

type stubRuntime struct {
	err      error
	enqueued []contracts.QueueMessage
	snapshot contracts.RuntimeSnapshot
}

func (rt *stubRuntime) Enqueue(message contracts.QueueMessage) error {
	if rt.err != nil {
		return rt.err
	}
	rt.enqueued = append(rt.enqueued, message)
	return nil
}

func (rt *stubRuntime) Snapshot() contracts.RuntimeSnapshot {
	return rt.snapshot
}

func TestHealthDoesNotRequireAuth(t *testing.T) {
	server, _ := newTestServer(t)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body map[string]any
	decodeJSON(t, rec.Body.Bytes(), &body)
	if body["ok"] != true || body["app"] != appName || body["version"] != appVersion {
		t.Fatalf("health body = %#v", body)
	}
}

func TestMCPAuthMissingWrongAndCorrectToken(t *testing.T) {
	server, rt := newTestServer(t)

	tests := []struct {
		name       string
		auth       string
		wantStatus int
	}{
		{name: "missing", wantStatus: http.StatusUnauthorized},
		{name: "wrong", auth: "Bearer wrong", wantStatus: http.StatusForbidden},
		{name: "correct", auth: "Bearer secret-token", wantStatus: http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postRPC(server, tt.auth, `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
	if len(rt.enqueued) != 0 {
		t.Fatalf("enqueued = %d, want 0", len(rt.enqueued))
	}
}

func TestInitializeReturnsProtocolVersionAndCapabilities(t *testing.T) {
	server, _ := newTestServer(t)

	rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"codex","version":"1.0"}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Result struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	decodeJSON(t, rec.Body.Bytes(), &response)
	if response.Result.ProtocolVersion != "2025-06-18" {
		t.Fatalf("protocolVersion = %q, want %q", response.Result.ProtocolVersion, "2025-06-18")
	}
	if response.Result.ServerInfo.Name != appName || response.Result.ServerInfo.Version != appVersion {
		t.Fatalf("serverInfo = %+v", response.Result.ServerInfo)
	}
	if _, ok := response.Result.Capabilities["tools"]; !ok {
		t.Fatalf("capabilities = %#v", response.Result.Capabilities)
	}
}

func TestToolsListIncludesActionsAndStateTool(t *testing.T) {
	server, _ := newTestServer(t)

	rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":"list-1","method":"tools/list","params":{}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	decodeJSON(t, rec.Body.Bytes(), &response)
	names := map[string]bool{}
	for _, tool := range response.Result.Tools {
		names[tool.Name] = true
	}
	for _, name := range []string{
		actionSay,
		actionTaskStart,
		actionTaskProgress,
		actionTaskDone,
		actionTaskError,
		actionEmotionSet,
		actionStatePreview,
		toolStateGet,
	} {
		if !names[name] {
			t.Fatalf("missing tool %q in %#v", name, names)
		}
	}
}

func TestToolsListIncludesInputSchemaDescriptions(t *testing.T) {
	server, _ := newTestServer(t)

	rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":"list-2","method":"tools/list","params":{}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				Description string         `json:"description"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	decodeJSON(t, rec.Body.Bytes(), &response)

	tools := map[string]struct {
		Description string
		InputSchema map[string]any
	}{}
	for _, tool := range response.Result.Tools {
		tools[tool.Name] = struct {
			Description string
			InputSchema map[string]any
		}{
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		}
	}

	sayTool, ok := tools[actionSay]
	if !ok {
		t.Fatalf("missing tool %q", actionSay)
	}
	if sayTool.Description == "" {
		t.Fatalf("say tool description is empty")
	}
	if sayTool.InputSchema["type"] != "object" {
		t.Fatalf("say inputSchema.type = %#v, want object", sayTool.InputSchema["type"])
	}
	properties, ok := sayTool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("say properties = %#v", sayTool.InputSchema["properties"])
	}
	textProperty, ok := properties["text"].(map[string]any)
	if !ok {
		t.Fatalf("say text property = %#v", properties["text"])
	}
	if textProperty["description"] != "Speech bubble text." {
		t.Fatalf("say text description = %#v", textProperty["description"])
	}
	required, ok := sayTool.InputSchema["required"].([]any)
	if !ok || len(required) != 1 || required[0] != "text" {
		t.Fatalf("say required = %#v", sayTool.InputSchema["required"])
	}

	emotionTool, ok := tools[actionEmotionSet]
	if !ok {
		t.Fatalf("missing tool %q", actionEmotionSet)
	}
	emotionProps, ok := emotionTool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("emotion properties = %#v", emotionTool.InputSchema["properties"])
	}
	emotionProperty, ok := emotionProps["emotion"].(map[string]any)
	if !ok {
		t.Fatalf("emotion property = %#v", emotionProps["emotion"])
	}
	enumValues, ok := emotionProperty["enum"].([]any)
	if !ok || len(enumValues) == 0 {
		t.Fatalf("emotion enum = %#v", emotionProperty["enum"])
	}
	if emotionProperty["description"] != "Emotion to apply temporarily." {
		t.Fatalf("emotion description = %#v", emotionProperty["description"])
	}

	previewTool, ok := tools[actionStatePreview]
	if !ok {
		t.Fatalf("missing tool %q", actionStatePreview)
	}
	previewProps, ok := previewTool.InputSchema["properties"].(map[string]any)
	if !ok {
		t.Fatalf("preview properties = %#v", previewTool.InputSchema["properties"])
	}
	spriteProperty, ok := previewProps["sprite"].(map[string]any)
	if !ok {
		t.Fatalf("preview sprite property = %#v", previewProps["sprite"])
	}
	spriteEnum, ok := spriteProperty["enum"].([]any)
	if !ok || len(spriteEnum) != 9 {
		t.Fatalf("preview sprite enum = %#v", spriteProperty["enum"])
	}

	stateTool, ok := tools[toolStateGet]
	if !ok {
		t.Fatalf("missing tool %q", toolStateGet)
	}
	if stateTool.InputSchema["type"] != "object" {
		t.Fatalf("state.get inputSchema.type = %#v, want object", stateTool.InputSchema["type"])
	}
}

func TestToolsCallStateGetReturnsSnapshot(t *testing.T) {
	server, _ := newTestServer(t)

	rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"state.get","arguments":{}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	decodeJSON(t, rec.Body.Bytes(), &response)
	if response.Result.IsError {
		t.Fatalf("unexpected tool error: %+v", response.Result)
	}
	var snapshot contracts.RuntimeSnapshot
	decodeJSON(t, []byte(response.Result.Content[0].Text), &snapshot)
	if snapshot.State != contracts.SpriteIdle || snapshot.QueueDepth != 2 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
}

func TestToolsCallQueuesActionAndPreservesSourceAndRequestID(t *testing.T) {
	server, rt := newTestServer(t)

	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":"call-1","method":"tools/call","params":{"name":"task.done","arguments":{}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set(headerAuthorization, "Bearer secret-token")
	req.Header.Set(headerSource, "codex/cli_1.2")
	req.Header.Set(headerRequestID, "client-request-1")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(rt.enqueued) != 1 {
		t.Fatalf("enqueued = %d, want 1", len(rt.enqueued))
	}
	message := rt.enqueued[0]
	if message.Source != "codex/cli_1.2" {
		t.Fatalf("source = %q, want codex/cli_1.2", message.Source)
	}
	if message.RequestID != "client-request-1" {
		t.Fatalf("requestID = %q, want client-request-1", message.RequestID)
	}
	if message.Action != actionTaskDone {
		t.Fatalf("action = %q, want %q", message.Action, actionTaskDone)
	}
}

func TestToolsCallStatePreviewQueuesPreviewAction(t *testing.T) {
	server, rt := newTestServer(t)

	rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":"preview-1","method":"tools/call","params":{"name":"state.preview","arguments":{"sprite":"run_left","durationMs":1500}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(rt.enqueued) != 1 {
		t.Fatalf("enqueued = %d, want 1", len(rt.enqueued))
	}
	msg := rt.enqueued[0]
	if msg.Action != actionStatePreview {
		t.Fatalf("action = %q, want %q", msg.Action, actionStatePreview)
	}
	if got := msg.Payload["sprite"]; got != "run_left" {
		t.Fatalf("sprite = %#v, want run_left", got)
	}
	if got := msg.Payload["durationMs"]; got != 1500 {
		t.Fatalf("durationMs = %#v, want 1500", got)
	}
}

func TestToolsCallAppliesDefaultsAndFallbackSource(t *testing.T) {
	server, rt := newTestServer(t)

	rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"emotion.set","arguments":{"emotion":"jumping"}}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if len(rt.enqueued) != 1 {
		t.Fatalf("enqueued = %d, want 1", len(rt.enqueued))
	}
	message := rt.enqueued[0]
	if message.Source != defaultSource {
		t.Fatalf("source = %q, want %q", message.Source, defaultSource)
	}
	if got := message.Payload["durationMs"]; got != defaultEmotionDuration {
		t.Fatalf("durationMs = %#v, want %d", got, defaultEmotionDuration)
	}
}

func TestToolsCallValidationAndSourceErrorsReturnToolErrors(t *testing.T) {
	server, _ := newTestServer(t)

	tests := []struct {
		name          string
		body          string
		wantToolError bool
	}{
		{
			name:          "missing say text",
			body:          `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say","arguments":{}}}`,
			wantToolError: true,
		},
		{
			name:          "unsupported action",
			body:          `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"dance","arguments":{}}}`,
			wantToolError: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := postRPC(server, "Bearer secret-token", tt.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d, body %s", rec.Code, http.StatusOK, rec.Body.String())
			}
			if tt.wantToolError {
				var response struct {
					Result struct {
						IsError bool `json:"isError"`
					} `json:"result"`
				}
				decodeJSON(t, rec.Body.Bytes(), &response)
				if !response.Result.IsError {
					t.Fatalf("expected tool error: %s", rec.Body.String())
				}
				return
			}
			var response struct {
				Error map[string]any `json:"error"`
			}
			decodeJSON(t, rec.Body.Bytes(), &response)
			if response.Error == nil {
				t.Fatalf("expected protocol error: %s", rec.Body.String())
			}
		})
	}

	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say","arguments":{"text":"hello"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set(headerAuthorization, "Bearer secret-token")
	req.Header.Set(headerSource, "codex cli")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var response struct {
		Result struct {
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	decodeJSON(t, rec.Body.Bytes(), &response)
	if !response.Result.IsError {
		t.Fatalf("expected invalid source tool error")
	}
}

func TestRuntimeUnavailableReturnsToolError(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{name: "queue full", err: errors.New("runtime queue full")},
		{name: "closed", err: errors.New("runtime queue closed")},
		{name: "unavailable", err: errors.New("runtime unavailable")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, _ := newTestServer(t)
			server.runtime.(*stubRuntime).err = tt.err

			rec := postRPC(server, "Bearer secret-token", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"say","arguments":{"text":"hello"}}}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			var response struct {
				Result struct {
					IsError bool `json:"isError"`
				} `json:"result"`
			}
			decodeJSON(t, rec.Body.Bytes(), &response)
			if !response.Result.IsError {
				t.Fatalf("expected runtime tool error")
			}
		})
	}
}

func newTestServer(t *testing.T) (*Server, *stubRuntime) {
	t.Helper()
	rt := &stubRuntime{
		snapshot: contracts.RuntimeSnapshot{
			State:      contracts.SpriteIdle,
			Emotion:    contracts.SpriteIdle,
			Task:       contracts.TaskSnapshot{Status: contracts.TaskStatusNone},
			QueueDepth: 2,
		},
	}
	server := New(settings.HTTPSettings{
		Host:  settings.DefaultHost,
		Port:  settings.DefaultPort,
		Token: "secret-token",
	}, rt)
	server.now = func() time.Time {
		return time.Date(2026, 5, 21, 12, 0, 0, 123, time.UTC)
	}
	return server, rt
}

func postRPC(server *Server, auth string, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if auth != "" {
		req.Header.Set(headerAuthorization, auth)
	}
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	return rec
}

func decodeJSON(t *testing.T, data []byte, out any) {
	t.Helper()
	if err := json.Unmarshal(data, out); err != nil {
		t.Fatalf("decode json %q: %v", string(data), err)
	}
}
