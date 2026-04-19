package fanout

import "context"

type Fanout[T any] interface {
	Subscribe(chan T)
	Unsubscribe(chan T)
	Publish(T)
}

type fanout[T any] struct {
	chans  map[chan T]struct{}
	cmdCh  chan fanoutCmd[T]
	dataCh chan T
}

type fanoutCmd[T any] func(*fanout[T])

func New[T any](ctx context.Context) Fanout[T] {
	f := &fanout[T]{
		chans: make(map[chan T]struct{}),
		cmdCh: make(chan fanoutCmd[T]),
	}

	go f.run(ctx)

	return f
}

func (f *fanout[T]) Subscribe(ch chan T) {
	f.cmdCh <- func(f *fanout[T]) {
		f.chans[ch] = struct{}{}
	}
}

func (f *fanout[T]) Unsubscribe(ch chan T) {
	delete(f.chans, ch)
}

func (f *fanout[T]) Publish(value T) {
	f.dataCh <- value
}

func (f *fanout[T]) Stop() {
	f.cmdCh <- nil
}

func (f *fanout[T]) run(ctx context.Context) {
loop:
	for {
		select {
		case <-ctx.Done():
			break loop
		case cmd := <-f.cmdCh:
			cmd(f)
		case value := <-f.dataCh:
			for ch := range f.chans {
				select {
				case ch <- value:
				default:
				}
			}
		}
	}
}
