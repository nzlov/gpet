package contracts

import "time"

const (
	EventRuntimeSnapshot = "runtime.snapshot"
	QueueCapacity        = 128
)

type SpriteAction string

const (
	SpriteIdle     SpriteAction = "idle"
	SpriteRunRight SpriteAction = "run_right"
	SpriteRunLeft  SpriteAction = "run_left"
	SpriteWaving   SpriteAction = "waving"
	SpriteJumping  SpriteAction = "jumping"
	SpriteFailed   SpriteAction = "failed"
	SpriteWaiting  SpriteAction = "waiting"
	SpriteRunning  SpriteAction = "running"
	SpriteReview   SpriteAction = "review"
)

var SpriteActions = []SpriteAction{
	SpriteIdle,
	SpriteRunRight,
	SpriteRunLeft,
	SpriteWaving,
	SpriteJumping,
	SpriteFailed,
	SpriteWaiting,
	SpriteRunning,
	SpriteReview,
}

func IsSpriteAction(value string) bool {
	for _, action := range SpriteActions {
		if string(action) == value {
			return true
		}
	}
	return false
}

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
	State      SpriteAction   `json:"state"`
	Emotion    SpriteAction   `json:"emotion"`
	Sprite     SpriteAction   `json:"sprite"`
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
