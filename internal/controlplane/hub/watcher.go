package hub

import (
	"beanstack/api/types"
	"context"
	"time"

	"go.uber.org/zap"
)

type nodeWatcher struct {
	logger     *zap.SugaredLogger
	stream     func(ctx context.Context, publish func(*types.Event)) error
	publish    func(*types.Event)
	wait       func(ctx context.Context, delay time.Duration) bool
	firstDelay time.Duration
	maxDelay   time.Duration
}

func (w *nodeWatcher) run(ctx context.Context) {
	delay := w.firstDelay

	for {
		delivered := false

		err := w.stream(ctx, func(event *types.Event) {
			delivered = true

			w.publish(event)
		})
		if ctx.Err() != nil {
			return
		}

		if delivered {
			delay = w.firstDelay
		}

		w.logger.Warnf("event stream from node ended, opening it again in %s: %s", delay, err)

		if !w.wait(ctx, delay) {
			return
		}

		delay = min(delay*2, w.maxDelay)
	}
}
