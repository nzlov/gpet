package runtime

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"gpet/internal/contracts"
)

const (
	ActionSay          = "say"
	ActionTaskStart    = "task.start"
	ActionTaskProgress = "task.progress"
	ActionTaskDone     = "task.done"
	ActionTaskError    = "task.error"
	ActionEmotionSet   = "emotion.set"
	ActionUIClick      = "ui.click"

	defaultSayDuration     = 4 * time.Second
	defaultEmotionDuration = 3 * time.Second
	defaultClickDuration   = 2 * time.Second
	minDuration            = time.Second
	maxDuration            = 30 * time.Second
)

var (
	ErrClosed    = errors.New("runtime queue closed")
	ErrQueueFull = errors.New("runtime queue full")
)

type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time {
	return time.Now()
}

type Option func(*Runtime)

func WithClock(clock Clock) Option {
	return func(rt *Runtime) {
		if clock != nil {
			rt.clock = clock
		}
	}
}

type Runtime struct {
	clock Clock

	closed bool
	queue  []contracts.QueueMessage

	sequence uint64
	state    contracts.RuntimeState
	emotion  contracts.Emotion
	base     contracts.Emotion
	sprite   string

	task   contracts.TaskSnapshot
	bubble contracts.BubbleSnapshot

	speakingReturnState contracts.RuntimeState
	speakingReturn      func()
	bubbleExpiresAt     time.Time
	emotionOverride     *emotionOverride
}

type emotionOverride struct {
	emotion   contracts.Emotion
	expiresAt time.Time
}

func New(opts ...Option) *Runtime {
	rt := &Runtime{
		clock:    realClock{},
		state:    contracts.RuntimeStateLoading,
		emotion:  contracts.EmotionNeutral,
		base:     contracts.EmotionNeutral,
		sprite:   "idle",
		task:     contracts.TaskSnapshot{Status: contracts.TaskStatusNone},
		sequence: 1,
	}
	for _, opt := range opts {
		opt(rt)
	}
	return rt
}

func (rt *Runtime) Ready() contracts.RuntimeSnapshot {
	rt.cancelBubble()
	rt.setState(contracts.RuntimeStateIdle)
	rt.setBaseEmotion(contracts.EmotionNeutral)
	return rt.Snapshot()
}

func (rt *Runtime) Enqueue(message contracts.QueueMessage) error {
	if rt.closed {
		return ErrClosed
	}
	if len(rt.queue) >= contracts.QueueCapacity {
		return ErrQueueFull
	}
	rt.queue = append(rt.queue, message)
	sort.SliceStable(rt.queue, func(i, j int) bool {
		return rt.queue[i].ReceivedAt.Before(rt.queue[j].ReceivedAt)
	})
	rt.bump()
	return nil
}

func (rt *Runtime) Close() {
	if rt.closed {
		return
	}
	rt.closed = true
	rt.bump()
}

func (rt *Runtime) QueueDepth() int {
	return len(rt.queue)
}

func (rt *Runtime) ProcessAll() error {
	for len(rt.queue) > 0 {
		if err := rt.ProcessNext(); err != nil {
			return err
		}
	}
	return nil
}

func (rt *Runtime) ProcessNext() error {
	rt.Step()
	if len(rt.queue) == 0 {
		return nil
	}
	message := rt.queue[0]
	copy(rt.queue, rt.queue[1:])
	rt.queue = rt.queue[:len(rt.queue)-1]
	rt.bump()
	return rt.apply(message)
}

func (rt *Runtime) Step() contracts.RuntimeSnapshot {
	now := rt.clock.Now()
	if rt.bubble.Visible && !rt.bubbleExpiresAt.IsZero() && !now.Before(rt.bubbleExpiresAt) {
		rt.clearSpeech()
		if rt.speakingReturn != nil {
			rt.speakingReturn()
			rt.speakingReturn = nil
		}
		if rt.speakingReturnState != "" {
			rt.setState(rt.speakingReturnState)
		}
		rt.speakingReturnState = ""
	}
	if rt.emotionOverride != nil && !now.Before(rt.emotionOverride.expiresAt) {
		rt.emotionOverride = nil
		rt.setEmotion(rt.base)
	}
	return rt.Snapshot()
}

func (rt *Runtime) Snapshot() contracts.RuntimeSnapshot {
	return contracts.RuntimeSnapshot{
		Type:       contracts.EventRuntimeSnapshot,
		Sequence:   rt.sequence,
		State:      rt.state,
		Emotion:    rt.emotion,
		Sprite:     rt.sprite,
		Task:       rt.task,
		Bubble:     rt.bubble,
		QueueDepth: len(rt.queue),
	}
}

func (rt *Runtime) apply(message contracts.QueueMessage) error {
	switch message.Action {
	case ActionSay:
		return rt.applySay(message)
	case ActionTaskStart:
		return rt.applyTaskStart(message)
	case ActionTaskProgress:
		return rt.applyTaskProgress(message)
	case ActionTaskDone:
		return rt.applyTaskDone(message)
	case ActionTaskError:
		return rt.applyTaskError(message)
	case ActionEmotionSet:
		return rt.applyEmotionSet(message)
	case ActionUIClick:
		return rt.applyUIClick(message)
	default:
		return fmt.Errorf("unsupported runtime action %q", message.Action)
	}
}

func (rt *Runtime) applySay(message contracts.QueueMessage) error {
	text := stringValue(message.Payload, "text")
	if text == "" {
		return errors.New("say text is required")
	}
	emotion, err := optionalEmotion(message.Payload, "emotion")
	if err != nil {
		return err
	}
	duration := durationValue(message.Payload, "durationMs", defaultSayDuration)
	rt.showBubble(text, duration, func() {
		rt.setState(rt.returnState())
	}, false)
	rt.setState(contracts.RuntimeStateSpeaking)
	if emotion != "" {
		rt.setBaseEmotion(emotion)
	} else {
		rt.setEmotion(rt.base)
	}
	return nil
}

func (rt *Runtime) applyTaskStart(message contracts.QueueMessage) error {
	label := stringValue(message.Payload, "label")
	if label == "" {
		return errors.New("task.start label is required")
	}
	rt.cancelBubble()
	rt.task = contracts.TaskSnapshot{
		Status:    contracts.TaskStatusRunning,
		Label:     label,
		RequestID: message.RequestID,
	}
	rt.setState(contracts.RuntimeStateWorking)
	rt.setBaseEmotion(contracts.EmotionWorking)
	if text := stringValue(message.Payload, "text"); text != "" {
		rt.showBubble(text, defaultSayDuration, nil, true)
	}
	rt.bump()
	return nil
}

func (rt *Runtime) applyTaskProgress(message contracts.QueueMessage) error {
	if label := stringValue(message.Payload, "label"); label != "" {
		rt.task.Label = label
	}
	if text := stringValue(message.Payload, "text"); text != "" {
		rt.showBubble(text, defaultSayDuration, nil, true)
	}
	rt.bump()
	return nil
}

func (rt *Runtime) applyTaskDone(message contracts.QueueMessage) error {
	text := stringValue(message.Payload, "text")
	if text == "" {
		text = "任务完成"
	}
	rt.task.Status = contracts.TaskStatusDone
	if rt.task.RequestID == "" {
		rt.task.RequestID = message.RequestID
	}
	rt.showBubble(text, defaultSayDuration, func() {
		rt.task = contracts.TaskSnapshot{Status: contracts.TaskStatusNone}
		rt.setBaseEmotion(contracts.EmotionNeutral)
		rt.setState(contracts.RuntimeStateIdle)
		rt.bump()
	}, false)
	rt.setState(contracts.RuntimeStateSpeaking)
	rt.setBaseEmotion(contracts.EmotionHappy)
	rt.bump()
	return nil
}

func (rt *Runtime) applyTaskError(message contracts.QueueMessage) error {
	text := stringValue(message.Payload, "text")
	if text == "" {
		return errors.New("task.error text is required")
	}
	rt.task.Status = contracts.TaskStatusError
	if rt.task.RequestID == "" {
		rt.task.RequestID = message.RequestID
	}
	rt.showBubble(text, defaultSayDuration, func() {
		rt.task = contracts.TaskSnapshot{Status: contracts.TaskStatusNone}
		rt.setBaseEmotion(contracts.EmotionNeutral)
		rt.setState(contracts.RuntimeStateIdle)
		rt.bump()
	}, false)
	rt.setState(contracts.RuntimeStateError)
	rt.setBaseEmotion(contracts.EmotionError)
	rt.bump()
	return nil
}

func (rt *Runtime) applyEmotionSet(message contracts.QueueMessage) error {
	emotion, err := requiredEmotion(message.Payload, "emotion")
	if err != nil {
		return err
	}
	expiresAt := rt.clock.Now().Add(durationValue(message.Payload, "durationMs", defaultEmotionDuration))
	rt.emotionOverride = &emotionOverride{emotion: emotion, expiresAt: expiresAt}
	rt.setEmotion(emotion)
	return nil
}

func (rt *Runtime) applyUIClick(message contracts.QueueMessage) error {
	if rt.state == contracts.RuntimeStateWorking || rt.task.Status == contracts.TaskStatusRunning {
		rt.setEmotion(contracts.EmotionWorking)
		return nil
	}
	rt.showBubble("你好", defaultClickDuration, func() {
		rt.setBaseEmotion(contracts.EmotionNeutral)
		rt.setState(contracts.RuntimeStateIdle)
	}, false)
	rt.setState(contracts.RuntimeStateSpeaking)
	rt.setBaseEmotion(contracts.EmotionHappy)
	return nil
}

func (rt *Runtime) showBubble(text string, duration time.Duration, onExpire func(), keepState bool) {
	expiresAt := rt.clock.Now().Add(duration)
	rt.bubble = contracts.BubbleSnapshot{
		Visible:   true,
		Text:      text,
		ExpiresAt: expiresAt.UTC().Format(time.RFC3339Nano),
	}
	rt.bubbleExpiresAt = expiresAt
	rt.speakingReturn = onExpire
	if keepState {
		rt.speakingReturnState = ""
	} else {
		rt.speakingReturnState = rt.returnState()
	}
	rt.bump()
}

func (rt *Runtime) clearSpeech() {
	if !rt.bubble.Visible && rt.bubble.Text == "" {
		return
	}
	rt.bubble = contracts.BubbleSnapshot{}
	rt.bubbleExpiresAt = time.Time{}
	rt.bump()
}

func (rt *Runtime) cancelBubble() {
	rt.clearSpeech()
	rt.speakingReturn = nil
	rt.speakingReturnState = ""
}

func (rt *Runtime) returnState() contracts.RuntimeState {
	if rt.task.Status == contracts.TaskStatusRunning {
		return contracts.RuntimeStateWorking
	}
	if rt.state == contracts.RuntimeStateLoading {
		return contracts.RuntimeStateLoading
	}
	return contracts.RuntimeStateIdle
}

func (rt *Runtime) setState(state contracts.RuntimeState) {
	if rt.state == state {
		return
	}
	rt.state = state
	rt.sprite = spriteFor(state, rt.emotion)
	rt.bump()
}

func (rt *Runtime) setBaseEmotion(emotion contracts.Emotion) {
	if emotion == "" {
		emotion = contracts.EmotionNeutral
	}
	rt.base = emotion
	if rt.emotionOverride == nil {
		rt.setEmotion(emotion)
		return
	}
	rt.sprite = spriteFor(rt.state, rt.emotion)
}

func (rt *Runtime) setEmotion(emotion contracts.Emotion) {
	if emotion == "" {
		emotion = contracts.EmotionNeutral
	}
	if rt.emotion == emotion {
		return
	}
	rt.emotion = emotion
	rt.sprite = spriteFor(rt.state, emotion)
	rt.bump()
}

func (rt *Runtime) bump() {
	rt.sequence++
}

func spriteFor(state contracts.RuntimeState, emotion contracts.Emotion) string {
	switch {
	case emotion == contracts.EmotionHappy:
		return "happy"
	case emotion == contracts.EmotionWorking:
		return "working"
	case emotion == contracts.EmotionError:
		return "error"
	case emotion == contracts.EmotionSleeping || state == contracts.RuntimeStateSleeping:
		return "sleeping"
	case state == contracts.RuntimeStateWorking:
		return "working"
	case state == contracts.RuntimeStateError:
		return "error"
	default:
		return "idle"
	}
}

func stringValue(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	value, ok := payload[key]
	if !ok {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	default:
		return ""
	}
}

func durationValue(payload map[string]any, key string, fallback time.Duration) time.Duration {
	if payload == nil {
		return fallback
	}
	value, ok := payload[key]
	if !ok {
		return fallback
	}
	var ms int64
	switch typed := value.(type) {
	case int:
		ms = int64(typed)
	case int64:
		ms = typed
	case float64:
		ms = int64(typed)
	default:
		return fallback
	}
	duration := time.Duration(ms) * time.Millisecond
	if duration < minDuration {
		return minDuration
	}
	if duration > maxDuration {
		return maxDuration
	}
	return duration
}

func optionalEmotion(payload map[string]any, key string) (contracts.Emotion, error) {
	value := stringValue(payload, key)
	if value == "" {
		return "", nil
	}
	return parseEmotion(value)
}

func requiredEmotion(payload map[string]any, key string) (contracts.Emotion, error) {
	value := stringValue(payload, key)
	if value == "" {
		return "", fmt.Errorf("%s is required", key)
	}
	return parseEmotion(value)
}

func parseEmotion(value string) (contracts.Emotion, error) {
	emotion := contracts.Emotion(value)
	switch emotion {
	case contracts.EmotionNeutral,
		contracts.EmotionHappy,
		contracts.EmotionWorking,
		contracts.EmotionError,
		contracts.EmotionSleeping:
		return emotion, nil
	default:
		return "", fmt.Errorf("unsupported emotion %q", value)
	}
}
