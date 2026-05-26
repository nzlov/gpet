package runtime

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"gpet/internal/contracts"
)

type fakeClock struct {
	now time.Time
}

func (c *fakeClock) Now() time.Time {
	return c.now
}

func (c *fakeClock) Advance(duration time.Duration) {
	c.now = c.now.Add(duration)
}

func TestInitialLoadingToIdle(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))

	initial := rt.Snapshot()
	if initial.State != contracts.SpriteReview {
		t.Fatalf("initial state = %q, want review", initial.State)
	}
	if initial.Sprite != "idle" {
		t.Fatalf("initial sprite = %q, want idle", initial.Sprite)
	}

	snapshot := rt.Ready()
	if snapshot.State != contracts.SpriteIdle {
		t.Fatalf("ready state = %q, want idle", snapshot.State)
	}
	if snapshot.Emotion != contracts.SpriteIdle {
		t.Fatalf("ready emotion = %q, want idle", snapshot.Emotion)
	}
	if snapshot.Task.Status != contracts.TaskStatusNone {
		t.Fatalf("ready task = %q, want none", snapshot.Task.Status)
	}
	if snapshot.Sprite != "idle" {
		t.Fatalf("ready sprite = %q, want idle", snapshot.Sprite)
	}
}

func TestQueueFIFOByReceivedAtCapacityAndClosed(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	later := message("later", "later", ActionSay, map[string]any{"text": "later"}, clock.Now().Add(time.Second))
	earlier := message("earlier", "earlier", ActionSay, map[string]any{"text": "earlier"}, clock.Now())
	if err := rt.Enqueue(later); err != nil {
		t.Fatalf("enqueue later: %v", err)
	}
	if err := rt.Enqueue(earlier); err != nil {
		t.Fatalf("enqueue earlier: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process earlier: %v", err)
	}
	if got := rt.Snapshot().Bubble.Text; got != "earlier" {
		t.Fatalf("first processed bubble = %q, want earlier", got)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process later: %v", err)
	}
	if got := rt.Snapshot().Bubble.Text; got != "later" {
		t.Fatalf("second processed bubble = %q, want later", got)
	}

	full := New(WithClock(clock))
	for i := 0; i < contracts.QueueCapacity; i++ {
		err := full.Enqueue(message(fmt.Sprintf("%d", i), "", ActionUIClick, nil, clock.Now().Add(time.Duration(i)*time.Millisecond)))
		if err != nil {
			t.Fatalf("fill queue at %d: %v", i, err)
		}
	}
	err := full.Enqueue(message("overflow", "", ActionUIClick, nil, clock.Now()))
	if !errors.Is(err, ErrQueueFull) {
		t.Fatalf("overflow error = %v, want ErrQueueFull", err)
	}

	full.Close()
	err = full.Enqueue(message("closed", "", ActionUIClick, nil, clock.Now()))
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("closed enqueue error = %v, want ErrClosed", err)
	}
}

func TestSayExpiresToPreviousState(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	err := rt.Enqueue(message("say", "req-1", ActionSay, map[string]any{
		"text":       "hello",
		"emotion":    "jumping",
		"durationMs": float64(1000),
	}, clock.Now()))
	if err != nil {
		t.Fatalf("enqueue say: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process say: %v", err)
	}

	speaking := rt.Snapshot()
	if speaking.State != contracts.SpriteWaving {
		t.Fatalf("say state = %q, want waving", speaking.State)
	}
	if speaking.Sprite != "waving" {
		t.Fatalf("say sprite = %q, want waving", speaking.Sprite)
	}
	if !speaking.Bubble.Visible || speaking.Bubble.Text != "hello" {
		t.Fatalf("say bubble = %+v, want visible hello", speaking.Bubble)
	}
	if speaking.Emotion != contracts.SpriteJumping {
		t.Fatalf("say emotion = %q, want jumping", speaking.Emotion)
	}

	clock.Advance(time.Second)
	expired := rt.Step()
	if expired.State != contracts.SpriteIdle {
		t.Fatalf("expired say state = %q, want idle", expired.State)
	}
	if expired.Bubble.Visible {
		t.Fatalf("expired say bubble visible = true, want false")
	}
}

func TestTaskTransitions(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	messages := []contracts.QueueMessage{
		message("start", "req-task", ActionTaskStart, map[string]any{"label": "Build", "text": "starting"}, clock.Now()),
		message("progress", "req-task", ActionTaskProgress, map[string]any{"label": "Test", "text": "testing"}, clock.Now().Add(time.Millisecond)),
		message("done", "req-task", ActionTaskDone, map[string]any{"text": "done"}, clock.Now().Add(2*time.Millisecond)),
	}
	for _, msg := range messages {
		if err := rt.Enqueue(msg); err != nil {
			t.Fatalf("enqueue %s: %v", msg.ID, err)
		}
	}

	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process start: %v", err)
	}
	started := rt.Snapshot()
	if started.State != contracts.SpriteRunning {
		t.Fatalf("task start state = %q, want running", started.State)
	}
	if started.Sprite != "running" {
		t.Fatalf("task start sprite = %q, want running", started.Sprite)
	}
	if started.Task.Status != contracts.TaskStatusRunning || started.Task.Label != "Build" || started.Task.RequestID != "req-task" {
		t.Fatalf("task start snapshot = %+v", started.Task)
	}

	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process progress: %v", err)
	}
	progress := rt.Snapshot()
	if progress.State != contracts.SpriteRunning {
		t.Fatalf("task progress state = %q, want running", progress.State)
	}
	if progress.Sprite != "running" {
		t.Fatalf("task progress sprite = %q, want running", progress.Sprite)
	}
	if progress.Task.Label != "Test" || progress.Bubble.Text != "testing" {
		t.Fatalf("task progress snapshot = task %+v bubble %+v", progress.Task, progress.Bubble)
	}

	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process done: %v", err)
	}
	done := rt.Snapshot()
	if done.State != contracts.SpriteWaving || done.Emotion != contracts.SpriteJumping {
		t.Fatalf("task done state/emotion = %q/%q, want waving/jumping", done.State, done.Emotion)
	}
	if done.Sprite != "waving" {
		t.Fatalf("task done sprite = %q, want waving", done.Sprite)
	}
	if done.Task.Status != contracts.TaskStatusDone {
		t.Fatalf("task done status = %q, want done", done.Task.Status)
	}

	clock.Advance(4 * time.Second)
	expired := rt.Step()
	if expired.State != contracts.SpriteIdle || expired.Task.Status != contracts.TaskStatusNone {
		t.Fatalf("task done expiry = state %q task %q, want idle/none", expired.State, expired.Task.Status)
	}
}

func TestTaskErrorExpiresToIdle(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	for _, msg := range []contracts.QueueMessage{
		message("start", "req-task", ActionTaskStart, map[string]any{"label": "Build"}, clock.Now()),
		message("error", "req-task", ActionTaskError, map[string]any{"text": "failed"}, clock.Now().Add(time.Millisecond)),
	} {
		if err := rt.Enqueue(msg); err != nil {
			t.Fatalf("enqueue %s: %v", msg.ID, err)
		}
	}
	if err := rt.ProcessAll(); err != nil {
		t.Fatalf("process all: %v", err)
	}
	failed := rt.Snapshot()
	if failed.State != contracts.SpriteFailed || failed.Emotion != contracts.SpriteFailed {
		t.Fatalf("task error state/emotion = %q/%q, want failed/failed", failed.State, failed.Emotion)
	}
	if failed.Sprite != "failed" {
		t.Fatalf("task error sprite = %q, want failed", failed.Sprite)
	}
	if failed.Task.Status != contracts.TaskStatusError || failed.Bubble.Text != "failed" {
		t.Fatalf("task error snapshot = task %+v bubble %+v", failed.Task, failed.Bubble)
	}

	clock.Advance(4 * time.Second)
	expired := rt.Step()
	if expired.State != contracts.SpriteIdle || expired.Task.Status != contracts.TaskStatusNone {
		t.Fatalf("task error expiry = state %q task %q, want idle/none", expired.State, expired.Task.Status)
	}
}

func TestActionSetTemporaryOverride(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	if err := rt.Enqueue(message("start", "req-task", ActionTaskStart, map[string]any{"label": "Build"}, clock.Now())); err != nil {
		t.Fatalf("enqueue start: %v", err)
	}
	if err := rt.Enqueue(message("emotion", "req-task", ActionEmotionSet, map[string]any{
		"emotion":    "jumping",
		"durationMs": 1000,
	}, clock.Now().Add(time.Millisecond))); err != nil {
		t.Fatalf("enqueue emotion: %v", err)
	}
	if err := rt.ProcessAll(); err != nil {
		t.Fatalf("process all: %v", err)
	}

	overridden := rt.Snapshot()
	if overridden.State != contracts.SpriteRunning || overridden.Task.Status != contracts.TaskStatusRunning {
		t.Fatalf("emotion override changed task state: %+v", overridden)
	}
	if overridden.Emotion != contracts.SpriteJumping {
		t.Fatalf("emotion override = %q, want jumping", overridden.Emotion)
	}
	if overridden.Sprite != "jumping" {
		t.Fatalf("emotion override sprite = %q, want jumping", overridden.Sprite)
	}

	clock.Advance(time.Second)
	expired := rt.Step()
	if expired.Emotion != contracts.SpriteRunning {
		t.Fatalf("expired emotion = %q, want running", expired.Emotion)
	}
	if expired.State != contracts.SpriteRunning || expired.Task.Status != contracts.TaskStatusRunning {
		t.Fatalf("expired override changed task state: %+v", expired)
	}
	if expired.Sprite != "running" {
		t.Fatalf("expired override sprite = %q, want running", expired.Sprite)
	}
}

func TestUIClickIdleVsRunning(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	if err := rt.Enqueue(message("idle-click", "", ActionUIClick, nil, clock.Now())); err != nil {
		t.Fatalf("enqueue idle click: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process idle click: %v", err)
	}
	idleClick := rt.Snapshot()
	if idleClick.State != contracts.SpriteWaving || idleClick.Emotion != contracts.SpriteJumping || !idleClick.Bubble.Visible {
		t.Fatalf("idle click snapshot = %+v, want waving jumping with bubble", idleClick)
	}
	if idleClick.Sprite != "waving" {
		t.Fatalf("idle click sprite = %q, want waving", idleClick.Sprite)
	}

	clock.Advance(2 * time.Second)
	rt.Step()
	if err := rt.Enqueue(message("start", "req-task", ActionTaskStart, map[string]any{"label": "Build"}, clock.Now())); err != nil {
		t.Fatalf("enqueue start: %v", err)
	}
	if err := rt.Enqueue(message("running-click", "", ActionUIClick, nil, clock.Now().Add(time.Millisecond))); err != nil {
		t.Fatalf("enqueue running click: %v", err)
	}
	if err := rt.ProcessAll(); err != nil {
		t.Fatalf("process running click: %v", err)
	}

	runningClick := rt.Snapshot()
	if runningClick.State != contracts.SpriteWaving || runningClick.Emotion != contracts.SpriteJumping || !runningClick.Bubble.Visible {
		t.Fatalf("running click snapshot = %+v, want waving jumping with bubble", runningClick)
	}
	if runningClick.Task.Status != contracts.TaskStatusRunning || runningClick.Task.Label != "Build" {
		t.Fatalf("running click task = %+v, want running Build", runningClick.Task)
	}
	if runningClick.Sprite != "waving" {
		t.Fatalf("running click sprite = %q, want waving", runningClick.Sprite)
	}
	clock.Advance(2 * time.Second)
	expiredClick := rt.Step()
	if expiredClick.State != contracts.SpriteRunning || expiredClick.Sprite != "running" {
		t.Fatalf("expired running click = state %q sprite %q, want running/running", expiredClick.State, expiredClick.Sprite)
	}
}

func TestUIDragSetsDirectionalSprites(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	if err := rt.Enqueue(message("drag-right", "", ActionUIDrag, map[string]any{"direction": "right"}, clock.Now())); err != nil {
		t.Fatalf("enqueue drag-right: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process drag-right: %v", err)
	}
	if got := rt.Snapshot().Sprite; got != "run_right" {
		t.Fatalf("drag-right sprite = %q, want run_right", got)
	}
	sequence := rt.Snapshot().Sequence
	if err := rt.Enqueue(message("drag-right-repeat", "", ActionUIDrag, map[string]any{"direction": "right"}, clock.Now().Add(time.Millisecond))); err != nil {
		t.Fatalf("enqueue drag-right-repeat: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process drag-right-repeat: %v", err)
	}
	if got := rt.Snapshot().Sprite; got != "run_right" {
		t.Fatalf("drag-right-repeat sprite = %q, want run_right", got)
	}
	if got := rt.Snapshot().Sequence; got != sequence+2 {
		t.Fatalf("drag-right-repeat sequence = %d, want %d", got, sequence+2)
	}

	if err := rt.Enqueue(message("drag-left", "", ActionUIDrag, map[string]any{"direction": "left"}, clock.Now().Add(time.Millisecond))); err != nil {
		t.Fatalf("enqueue drag-left: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process drag-left: %v", err)
	}
	if got := rt.Snapshot().Sprite; got != "run_left" {
		t.Fatalf("drag-left sprite = %q, want run_left", got)
	}
	if err := rt.Enqueue(message("click-after-drag", "", ActionUIClick, nil, clock.Now().Add(2*time.Millisecond))); err != nil {
		t.Fatalf("enqueue click-after-drag: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process click-after-drag: %v", err)
	}
	if got := rt.Snapshot().Sprite; got != "waving" {
		t.Fatalf("click-after-drag sprite = %q, want waving", got)
	}
	clock.Advance(defaultClickDuration)
	if got := rt.Step().Sprite; got != "idle" {
		t.Fatalf("expired drag sprite = %q, want idle", got)
	}
}

func TestSpriteForCoversNineStateNames(t *testing.T) {
	cases := []struct {
		state   contracts.SpriteAction
		emotion contracts.SpriteAction
		want    contracts.SpriteAction
	}{
		{state: contracts.SpriteReview, emotion: contracts.SpriteIdle, want: contracts.SpriteReview},
		{state: contracts.SpriteIdle, emotion: contracts.SpriteIdle, want: contracts.SpriteIdle},
		{state: contracts.SpriteWaving, emotion: contracts.SpriteIdle, want: contracts.SpriteWaving},
		{state: contracts.SpriteWaving, emotion: contracts.SpriteJumping, want: contracts.SpriteWaving},
		{state: contracts.SpriteIdle, emotion: contracts.SpriteJumping, want: contracts.SpriteJumping},
		{state: contracts.SpriteRunning, emotion: contracts.SpriteRunning, want: contracts.SpriteRunning},
		{state: contracts.SpriteWaiting, emotion: contracts.SpriteWaiting, want: contracts.SpriteWaiting},
		{state: contracts.SpriteFailed, emotion: contracts.SpriteFailed, want: contracts.SpriteFailed},
	}
	for _, tc := range cases {
		if got := spriteFor(tc.state, tc.emotion); got != tc.want {
			t.Fatalf("spriteFor(%q,%q) = %q, want %q", tc.state, tc.emotion, got, tc.want)
		}
	}
}

func TestStatePreviewCoversNineStateNamesAndExpires(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	for _, sprite := range contracts.SpriteActions {
		if err := rt.Enqueue(message("preview-"+string(sprite), "", ActionStatePreview, map[string]any{
			"sprite":     string(sprite),
			"durationMs": 1000,
		}, clock.Now())); err != nil {
			t.Fatalf("enqueue preview %s: %v", sprite, err)
		}
		if err := rt.ProcessNext(); err != nil {
			t.Fatalf("process preview %s: %v", sprite, err)
		}
		if got := rt.Snapshot().Sprite; got != sprite {
			t.Fatalf("preview sprite = %q, want %q", got, sprite)
		}
		clock.Advance(time.Second)
		if got := rt.Step().Sprite; got != "idle" {
			t.Fatalf("expired preview sprite = %q, want idle", got)
		}
	}
}

func message(id, requestID, action string, payload map[string]any, receivedAt time.Time) contracts.QueueMessage {
	return contracts.QueueMessage{
		ID:         id,
		RequestID:  requestID,
		Source:     "test",
		Kind:       "external",
		Action:     action,
		Payload:    payload,
		ReceivedAt: receivedAt,
	}
}
