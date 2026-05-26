package mcphttp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gpet/internal/contracts"
	"gpet/internal/settings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
)

const (
	appName    = "gpet"
	appVersion = "0.1.0"

	headerAuthorization = "Authorization"
	headerSource        = "X-GPet-Source"
	headerRequestID     = "X-GPet-Request-ID"

	defaultSource       = "unknown"
	messageKindExternal = "external"

	actionSay          = "say"
	actionTaskStart    = "task.start"
	actionTaskProgress = "task.progress"
	actionTaskDone     = "task.done"
	actionTaskError    = "task.error"
	actionEmotionSet   = "emotion.set"
	actionStatePreview = "state.preview"
	toolStateGet       = "state.get"

	defaultSayDuration     = 4000
	defaultEmotionDuration = 3000
	minDuration            = 1000
	maxDuration            = 30000
)

func spriteActionNames() []string {
	names := make([]string, 0, len(contracts.SpriteActions))
	for _, action := range contracts.SpriteActions {
		names = append(names, string(action))
	}
	return names
}

type Runtime interface {
	Enqueue(contracts.QueueMessage) error
	Snapshot() contracts.RuntimeSnapshot
}

type Server struct {
	settings settings.HTTPSettings
	runtime  Runtime
	now      func() time.Time
	handler  http.Handler
}

func New(httpSettings settings.HTTPSettings, runtime Runtime) *Server {
	s := &Server{
		settings: httpSettings,
		runtime:  runtime,
		now:      time.Now,
	}

	mcpSrv := mcpserver.NewMCPServer(
		appName,
		appVersion,
		mcpserver.WithToolCapabilities(false),
	)
	s.installTools(mcpSrv)

	streamable := mcpserver.NewStreamableHTTPServer(
		mcpSrv,
		mcpserver.WithStateLess(true),
		mcpserver.WithEndpointPath("/mcp"),
	)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.handleHealth)
	mux.Handle("/mcp", streamable)
	s.handler = withAuthorization(httpSettings.Token, mux)
	return s
}

func (s *Server) Addr() string {
	return net.JoinHostPort(s.settings.Host, strconv.Itoa(s.settings.Port))
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"app":     appName,
		"version": appVersion,
	})
}

func (s *Server) installTools(srv *mcpserver.MCPServer) {
	srv.AddTool(mcp.NewTool(
		actionSay,
		mcp.WithDescription("Show a speech bubble, optionally with emotion and duration."),
		mcp.WithString("text", mcp.Required(), mcp.Description("Speech bubble text.")),
		mcp.WithString("emotion",
			mcp.Description("Optional emotion to apply while the bubble is visible."),
			mcp.Enum(spriteActionNames()...),
		),
		mcp.WithNumber("durationMs", mcp.Description("Optional bubble duration in milliseconds.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionSay, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		actionTaskStart,
		mcp.WithDescription("Start a task and optionally speak."),
		mcp.WithString("label", mcp.Required(), mcp.Description("Task label shown in the UI.")),
		mcp.WithString("text", mcp.Description("Optional speech bubble text to show with the task start.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionTaskStart, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		actionTaskProgress,
		mcp.WithDescription("Update task label and/or speak progress."),
		mcp.WithString("label", mcp.Description("Optional replacement task label.")),
		mcp.WithString("text", mcp.Description("Optional speech bubble text for the progress update.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionTaskProgress, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		actionTaskDone,
		mcp.WithDescription("Mark the active task done."),
		mcp.WithString("text", mcp.Description("Optional completion speech bubble text.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionTaskDone, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		actionTaskError,
		mcp.WithDescription("Mark the active task failed and show an error bubble."),
		mcp.WithString("text", mcp.Required(), mcp.Description("Error speech bubble text.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionTaskError, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		actionEmotionSet,
		mcp.WithDescription("Temporarily set the pet emotion."),
		mcp.WithString("emotion",
			mcp.Required(),
			mcp.Description("Emotion to apply temporarily."),
			mcp.Enum(spriteActionNames()...),
		),
		mcp.WithNumber("durationMs", mcp.Description("Optional emotion duration in milliseconds.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionEmotionSet, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		actionStatePreview,
		mcp.WithDescription("Temporarily preview one of the 9 pet sprite actions."),
		mcp.WithString("sprite",
			mcp.Required(),
			mcp.Description("Sprite action to preview."),
			mcp.Enum(spriteActionNames()...),
		),
		mcp.WithNumber("durationMs", mcp.Description("Optional preview duration in milliseconds.")),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return s.handleQueueTool(req, actionStatePreview, req.GetArguments()), nil
	})

	srv.AddTool(mcp.NewTool(
		toolStateGet,
		mcp.WithDescription("Return the current runtime snapshot."),
	), func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		_ = ctx
		_ = req
		if s.runtime == nil {
			return mcp.NewToolResultError("runtime unavailable"), nil
		}
		snapshot := s.runtime.Snapshot()
		result, err := mcp.NewToolResultJSON(snapshot)
		if err != nil {
			return mcp.NewToolResultError("runtime unavailable"), nil
		}
		return result, nil
	})
}

func (s *Server) handleQueueTool(req mcp.CallToolRequest, action string, args map[string]any) *mcp.CallToolResult {
	if s.runtime == nil {
		return mcp.NewToolResultError("runtime unavailable")
	}
	payload, err := validateAction(action, args)
	if err != nil {
		return mcp.NewToolResultError(err.Error())
	}
	source, err := requestSource(req.Header)
	if err != nil {
		return mcp.NewToolResultError("invalid source")
	}

	receivedAt := s.now().UTC()
	requestID := requestIDFromHeader(req.Header)
	if requestID == "" {
		requestID = newID()
	}

	message := contracts.QueueMessage{
		ID:         newID(),
		RequestID:  requestID,
		Source:     source,
		Kind:       messageKindExternal,
		Action:     action,
		Payload:    payload,
		ReceivedAt: receivedAt,
	}
	if err := s.runtime.Enqueue(message); err != nil {
		return mcp.NewToolResultError("runtime unavailable")
	}

	result, err := mcp.NewToolResultJSON(map[string]any{
		"accepted":  true,
		"requestId": requestID,
		"queuedAt":  receivedAt.Format(time.RFC3339Nano),
	})
	if err != nil {
		return mcp.NewToolResultError("runtime unavailable")
	}
	return result
}

func withAuthorization(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/health" {
			next.ServeHTTP(w, r)
			return
		}
		auth := strings.TrimSpace(r.Header.Get(headerAuthorization))
		if auth == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "missing authorization"})
			return
		}
		bearer, ok := strings.CutPrefix(auth, "Bearer ")
		if !ok || bearer == "" || bearer != token {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "invalid token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestSource(header http.Header) (string, error) {
	source := strings.TrimSpace(header.Get(headerSource))
	if source == "" {
		source = defaultSource
	}
	if len(source) > 64 {
		return "", fmt.Errorf("source too long")
	}
	for _, ch := range source {
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '.' || ch == '_' || ch == '-' || ch == '/' {
			continue
		}
		return "", fmt.Errorf("source has invalid characters")
	}
	return source, nil
}

func requestIDFromHeader(header http.Header) string {
	return strings.TrimSpace(header.Get(headerRequestID))
}

func validateAction(action string, payload map[string]any) (map[string]any, error) {
	switch action {
	case actionSay:
		return validateSay(payload)
	case actionTaskStart:
		return validateTaskStart(payload)
	case actionTaskProgress:
		return validateTaskProgress(payload)
	case actionTaskDone:
		return validateTaskDone(payload)
	case actionTaskError:
		return validateTaskError(payload)
	case actionEmotionSet:
		return validateEmotionSet(payload)
	case actionStatePreview:
		return validateStatePreview(payload)
	default:
		return nil, fmt.Errorf("unsupported action")
	}
}

func validateSay(payload map[string]any) (map[string]any, error) {
	out := map[string]any{}
	text, err := requiredString(payload, "text", 240)
	if err != nil {
		return nil, err
	}
	out["text"] = text
	if emotion, ok, err := optionalEmotion(payload, "emotion"); err != nil {
		return nil, err
	} else if ok {
		out["emotion"] = emotion
	}
	if duration, ok, err := optionalDuration(payload, "durationMs"); err != nil {
		return nil, err
	} else if ok {
		out["durationMs"] = duration
	} else {
		out["durationMs"] = defaultSayDuration
	}
	return out, nil
}

func validateTaskStart(payload map[string]any) (map[string]any, error) {
	out := map[string]any{}
	label, err := requiredString(payload, "label", 120)
	if err != nil {
		return nil, err
	}
	out["label"] = label
	if text, ok, err := optionalString(payload, "text", 240); err != nil {
		return nil, err
	} else if ok {
		out["text"] = text
	}
	return out, nil
}

func validateTaskProgress(payload map[string]any) (map[string]any, error) {
	out := map[string]any{}
	if label, ok, err := optionalString(payload, "label", 120); err != nil {
		return nil, err
	} else if ok {
		out["label"] = label
	}
	if text, ok, err := optionalString(payload, "text", 240); err != nil {
		return nil, err
	} else if ok {
		out["text"] = text
	}
	return out, nil
}

func validateTaskDone(payload map[string]any) (map[string]any, error) {
	out := map[string]any{}
	if text, ok, err := optionalString(payload, "text", 240); err != nil {
		return nil, err
	} else if ok {
		out["text"] = text
	}
	return out, nil
}

func validateTaskError(payload map[string]any) (map[string]any, error) {
	out := map[string]any{}
	text, err := requiredString(payload, "text", 240)
	if err != nil {
		return nil, err
	}
	out["text"] = text
	return out, nil
}

func validateEmotionSet(payload map[string]any) (map[string]any, error) {
	out := map[string]any{}
	emotion, _, err := requiredEmotion(payload, "emotion")
	if err != nil {
		return nil, err
	}
	out["emotion"] = emotion
	if duration, ok, err := optionalDuration(payload, "durationMs"); err != nil {
		return nil, err
	} else if ok {
		out["durationMs"] = duration
	} else {
		out["durationMs"] = defaultEmotionDuration
	}
	return out, nil
}

func validateStatePreview(payload map[string]any) (map[string]any, error) {
	sprite, err := requiredString(payload, "sprite", 32)
	if err != nil {
		return nil, err
	}
	if !contracts.IsSpriteAction(sprite) {
		return nil, fmt.Errorf("sprite must be one of idle, run_right, run_left, waving, jumping, failed, waiting, running, review")
	}
	out := map[string]any{"sprite": sprite}
	if duration, ok, err := optionalDuration(payload, "durationMs"); err != nil {
		return nil, err
	} else if ok {
		out["durationMs"] = duration
	} else {
		out["durationMs"] = defaultSayDuration
	}
	return out, nil
}

func requiredString(payload map[string]any, key string, maxLen int) (string, error) {
	value, ok, err := optionalString(payload, key, maxLen)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("%s is required", key)
	}
	return value, nil
}

func optionalString(payload map[string]any, key string, maxLen int) (string, bool, error) {
	value, ok := payload[key]
	if !ok {
		return "", false, nil
	}
	text, ok := value.(string)
	if !ok {
		return "", false, fmt.Errorf("%s must be a string", key)
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false, fmt.Errorf("%s is required", key)
	}
	if len([]rune(text)) > maxLen {
		return "", false, fmt.Errorf("%s is too long", key)
	}
	return text, true, nil
}

func requiredEmotion(payload map[string]any, key string) (string, bool, error) {
	emotion, ok, err := optionalEmotion(payload, key)
	if err != nil {
		return "", false, err
	}
	if !ok {
		return "", false, fmt.Errorf("%s is required", key)
	}
	return emotion, true, nil
}

func optionalEmotion(payload map[string]any, key string) (string, bool, error) {
	value, ok, err := optionalString(payload, key, 32)
	if err != nil || !ok {
		return "", ok, err
	}
	if !contracts.IsSpriteAction(value) {
		return "", false, fmt.Errorf("unsupported emotion")
	}
	return value, true, nil
}

func optionalDuration(payload map[string]any, key string) (int, bool, error) {
	value, ok := payload[key]
	if !ok {
		return 0, false, nil
	}
	number, ok := value.(float64)
	if !ok || number != float64(int(number)) {
		return 0, false, fmt.Errorf("%s must be an integer", key)
	}
	duration := int(number)
	if duration < minDuration || duration > maxDuration {
		return 0, false, fmt.Errorf("%s out of range", key)
	}
	return duration, true, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func newID() string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err == nil {
		return hex.EncodeToString(raw[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 36)
}
