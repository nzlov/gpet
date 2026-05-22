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
	if initial.State != contracts.RuntimeStateLoading {
		t.Fatalf("initial state = %q, want loading", initial.State)
	}

	snapshot := rt.Ready()
	if snapshot.State != contracts.RuntimeStateIdle {
		t.Fatalf("ready state = %q, want idle", snapshot.State)
	}
	if snapshot.Emotion != contracts.EmotionNeutral {
		t.Fatalf("ready emotion = %q, want neutral", snapshot.Emotion)
	}
	if snapshot.Task.Status != contracts.TaskStatusNone {
		t.Fatalf("ready task = %q, want none", snapshot.Task.Status)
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
		"emotion":    "happy",
		"durationMs": float64(1000),
	}, clock.Now()))
	if err != nil {
		t.Fatalf("enqueue say: %v", err)
	}
	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process say: %v", err)
	}

	speaking := rt.Snapshot()
	if speaking.State != contracts.RuntimeStateSpeaking {
		t.Fatalf("say state = %q, want speaking", speaking.State)
	}
	if !speaking.Bubble.Visible || speaking.Bubble.Text != "hello" {
		t.Fatalf("say bubble = %+v, want visible hello", speaking.Bubble)
	}
	if speaking.Emotion != contracts.EmotionHappy {
		t.Fatalf("say emotion = %q, want happy", speaking.Emotion)
	}

	clock.Advance(time.Second)
	expired := rt.Step()
	if expired.State != contracts.RuntimeStateIdle {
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
	if started.State != contracts.RuntimeStateWorking {
		t.Fatalf("task start state = %q, want working", started.State)
	}
	if started.Task.Status != contracts.TaskStatusRunning || started.Task.Label != "Build" || started.Task.RequestID != "req-task" {
		t.Fatalf("task start snapshot = %+v", started.Task)
	}

	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process progress: %v", err)
	}
	progress := rt.Snapshot()
	if progress.State != contracts.RuntimeStateWorking {
		t.Fatalf("task progress state = %q, want working", progress.State)
	}
	if progress.Task.Label != "Test" || progress.Bubble.Text != "testing" {
		t.Fatalf("task progress snapshot = task %+v bubble %+v", progress.Task, progress.Bubble)
	}

	if err := rt.ProcessNext(); err != nil {
		t.Fatalf("process done: %v", err)
	}
	done := rt.Snapshot()
	if done.State != contracts.RuntimeStateSpeaking || done.Emotion != contracts.EmotionHappy {
		t.Fatalf("task done state/emotion = %q/%q, want speaking/happy", done.State, done.Emotion)
	}
	if done.Task.Status != contracts.TaskStatusDone {
		t.Fatalf("task done status = %q, want done", done.Task.Status)
	}

	clock.Advance(4 * time.Second)
	expired := rt.Step()
	if expired.State != contracts.RuntimeStateIdle || expired.Task.Status != contracts.TaskStatusNone {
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
	if failed.State != contracts.RuntimeStateError || failed.Emotion != contracts.EmotionError {
		t.Fatalf("task error state/emotion = %q/%q, want error/error", failed.State, failed.Emotion)
	}
	if failed.Task.Status != contracts.TaskStatusError || failed.Bubble.Text != "failed" {
		t.Fatalf("task error snapshot = task %+v bubble %+v", failed.Task, failed.Bubble)
	}

	clock.Advance(4 * time.Second)
	expired := rt.Step()
	if expired.State != contracts.RuntimeStateIdle || expired.Task.Status != contracts.TaskStatusNone {
		t.Fatalf("task error expiry = state %q task %q, want idle/none", expired.State, expired.Task.Status)
	}
}

func TestEmotionSetTemporaryOverride(t *testing.T) {
	clock := &fakeClock{now: time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)}
	rt := New(WithClock(clock))
	rt.Ready()

	if err := rt.Enqueue(message("start", "req-task", ActionTaskStart, map[string]any{"label": "Build"}, clock.Now())); err != nil {
		t.Fatalf("enqueue start: %v", err)
	}
	if err := rt.Enqueue(message("emotion", "req-task", ActionEmotionSet, map[string]any{
		"emotion":    "happy",
		"durationMs": 1000,
	}, clock.Now().Add(time.Millisecond))); err != nil {
		t.Fatalf("enqueue emotion: %v", err)
	}
	if err := rt.ProcessAll(); err != nil {
		t.Fatalf("process all: %v", err)
	}

	overridden := rt.Snapshot()
	if overridden.State != contracts.RuntimeStateWorking || overridden.Task.Status != contracts.TaskStatusRunning {
		t.Fatalf("emotion override changed task state: %+v", overridden)
	}
	if overridden.Emotion != contracts.EmotionHappy {
		t.Fatalf("emotion override = %q, want happy", overridden.Emotion)
	}

	clock.Advance(time.Second)
	expired := rt.Step()
	if expired.Emotion != contracts.EmotionWorking {
		t.Fatalf("expired emotion = %q, want working", expired.Emotion)
	}
	if expired.State != contracts.RuntimeStateWorking || expired.Task.Status != contracts.TaskStatusRunning {
		t.Fatalf("expired override changed task state: %+v", expired)
	}
}

func TestUIClickIdleVsWorking(t *testing.T) {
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
	if idleClick.State != contracts.RuntimeStateSpeaking || idleClick.Emotion != contracts.EmotionHappy || !idleClick.Bubble.Visible {
		t.Fatalf("idle click snapshot = %+v, want speaking happy with bubble", idleClick)
	}

	clock.Advance(2 * time.Second)
	rt.Step()
	if err := rt.Enqueue(message("start", "req-task", ActionTaskStart, map[string]any{"label": "Build"}, clock.Now())); err != nil {
		t.Fatalf("enqueue start: %v", err)
	}
	if err := rt.Enqueue(message("working-click", "", ActionUIClick, nil, clock.Now().Add(time.Millisecond))); err != nil {
		t.Fatalf("enqueue working click: %v", err)
	}
	if err := rt.ProcessAll(); err != nil {
		t.Fatalf("process working click: %v", err)
	}

	workingClick := rt.Snapshot()
	if workingClick.State != contracts.RuntimeStateWorking {
		t.Fatalf("working click state = %q, want working", workingClick.State)
	}
	if workingClick.Task.Status != contracts.TaskStatusRunning || workingClick.Task.Label != "Build" {
		t.Fatalf("working click task = %+v, want running Build", workingClick.Task)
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
