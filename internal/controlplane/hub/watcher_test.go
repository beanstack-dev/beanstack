package hub

import (
	"beanstack/api/types"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

var errRefused = errors.New("connection refused")

type attempt struct {
	events []*types.Event
	err    error
}

type scriptedStream struct {
	attempts []attempt
	opened   int
	cancel   context.CancelFunc
}

func (s *scriptedStream) stream(ctx context.Context, publish func(*types.Event)) error {
	s.opened++

	if s.opened > len(s.attempts) {
		s.cancel()

		return ctx.Err()
	}

	next := s.attempts[s.opened-1]

	for _, event := range next.events {
		publish(event)
	}

	return next.err
}

type recordedWaits struct {
	delays []time.Duration
}

func (r *recordedWaits) wait(ctx context.Context, delay time.Duration) bool {
	r.delays = append(r.delays, delay)

	return ctx.Err() == nil
}

type recordedEvents struct {
	events []*types.Event
}

func (r *recordedEvents) publish(event *types.Event) {
	r.events = append(r.events, event)
}

func newTestWatcher(script *scriptedStream, waits *recordedWaits, events *recordedEvents) *nodeWatcher {
	return &nodeWatcher{
		logger:     zap.NewNop().Sugar(),
		stream:     script.stream,
		publish:    events.publish,
		wait:       waits.wait,
		firstDelay: time.Second,
		maxDelay:   8 * time.Second,
	}
}

func TestAWatcherOpensTheStreamAgainAfterItBreaks(t *testing.T) {
	t.Parallel()

	// arrange
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	event := &types.Event{EventId: "placed"}
	script := &scriptedStream{
		cancel: cancel,
		attempts: []attempt{
			{err: errRefused},
			{events: []*types.Event{event}, err: errRefused},
		},
	}
	events := &recordedEvents{}
	watcher := newTestWatcher(script, &recordedWaits{}, events)

	// act
	watcher.run(ctx)

	// assert
	assert.Equal(t, 3, script.opened)
	assert.Equal(t, []*types.Event{event}, events.events)
}

func TestAWatcherWaitsLongerAfterEachAttemptThatDeliversNothing(t *testing.T) {
	t.Parallel()

	// arrange
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	script := &scriptedStream{
		cancel: cancel,
		attempts: []attempt{
			{err: errRefused},
			{err: errRefused},
			{err: errRefused},
			{err: errRefused},
			{err: errRefused},
		},
	}
	waits := &recordedWaits{}
	watcher := newTestWatcher(script, waits, &recordedEvents{})

	// act
	watcher.run(ctx)

	// assert
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 8 * time.Second}, waits.delays)
}

func TestAWatcherWaitsTheShortestTimeAgainAfterAStreamThatDeliveredEvents(t *testing.T) {
	t.Parallel()

	// arrange
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	script := &scriptedStream{
		cancel: cancel,
		attempts: []attempt{
			{err: errRefused},
			{err: errRefused},
			{events: []*types.Event{{EventId: "started"}}, err: errRefused},
		},
	}
	waits := &recordedWaits{}
	watcher := newTestWatcher(script, waits, &recordedEvents{})

	// act
	watcher.run(ctx)

	// assert
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, time.Second}, waits.delays)
}

func TestAWatcherStopsWhenItsContextEndsWhileItWaits(t *testing.T) {
	t.Parallel()

	// arrange
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	script := &scriptedStream{
		cancel:   cancel,
		attempts: []attempt{{err: errRefused}, {err: errRefused}},
	}
	waits := &recordedWaits{}
	watcher := newTestWatcher(script, waits, &recordedEvents{})
	watcher.wait = func(ctx context.Context, delay time.Duration) bool {
		cancel()

		return waits.wait(ctx, delay)
	}

	// act
	watcher.run(ctx)

	// assert
	assert.Equal(t, 1, script.opened)
}
