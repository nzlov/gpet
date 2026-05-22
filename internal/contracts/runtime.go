package contracts

import "time"

const (
	EventRuntimeSnapshot = "runtime.snapshot"
	QueueCapacity        = 128
)

type RuntimeState string

const (
	RuntimeStateLoading  RuntimeState = "loading"
	RuntimeStateIdle     RuntimeState = "idle"
	RuntimeStateSpeaking RuntimeState = "speaking"
	RuntimeStateWorking  RuntimeState = "working"
	RuntimeStateError    RuntimeState = "error"
	RuntimeStateSleeping RuntimeState = "sleeping"
)

type Emotion string

const (
	EmotionNeutral  Emotion = "neutral"
	EmotionHappy    Emotion = "happy"
	EmotionWorking  Emotion = "working"
	EmotionError    Emotion = "error"
	EmotionSleeping Emotion = "sleeping"
)

type TaskStatus string

const (
	TaskStatusNone    TaskStatus = "none"
	TaskStatusRunning TaskStatus = "running"
	TaskStatusDone    TaskStatus = "done"
	TaskStatusError   TaskStatus = "error"
)

type QueueMessage struct {
	ID         string         `json:"id"`
	RequestID  string         `json:"requestId"`
	Source     string         `json:"source"`
	Kind       string         `json:"kind"`
	Action     string         `json:"action"`
	Payload    map[string]any `json:"payload"`
	ReceivedAt time.Time      `json:"receivedAt"`
}

type RuntimeSnapshot struct {
	Type       string         `json:"type"`
	Sequence   uint64         `json:"sequence"`
	State      RuntimeState   `json:"state"`
	Emotion    Emotion        `json:"emotion"`
	Sprite     string         `json:"sprite"`
	Task       TaskSnapshot   `json:"task"`
	Bubble     BubbleSnapshot `json:"bubble"`
	QueueDepth int            `json:"queueDepth"`
}

type TaskSnapshot struct {
	Status    TaskStatus `json:"status"`
	Label     string     `json:"label"`
	RequestID string     `json:"requestId"`
}

type BubbleSnapshot struct {
	Visible   bool   `json:"visible"`
	Text      string `json:"text"`
	ExpiresAt string `json:"expiresAt"`
}
