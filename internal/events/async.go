package events

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

var (
	ErrRecorderQueueFull = errors.New("recorder queue full")
	ErrRecorderClosed    = errors.New("recorder closed")
)

// RecorderStats is a point-in-time view of the bounded asynchronous boundary.
// Written means the wrapped recorder accepted the event; it is not a claim of
// crash durability.
type RecorderStats struct {
	Enqueued         uint64
	Written          uint64
	DroppedQueueFull uint64
	RejectedClosed   uint64
	WriteFailures    uint64
	QueueDepth       int
	QueueCapacity    int
}

type RecorderStatsProvider interface {
	Stats() RecorderStats
}

// AsyncRecorder removes sink latency from the request path while bounding
// retained events. When full it drops the newest event, preserving FIFO order
// for events already admitted to the queue.
type AsyncRecorder struct {
	sink  Recorder
	queue chan Request
	done  chan struct{}

	stateMu sync.RWMutex
	closed  bool

	shutdownOnce sync.Once
	errMu        sync.Mutex
	shutdownErr  error

	enqueued         atomic.Uint64
	written          atomic.Uint64
	droppedQueueFull atomic.Uint64
	rejectedClosed   atomic.Uint64
	writeFailures    atomic.Uint64
}

func NewAsyncRecorder(sink Recorder, capacity int) (*AsyncRecorder, error) {
	if sink == nil {
		return nil, errors.New("async recorder requires a sink")
	}
	if capacity < 1 {
		return nil, fmt.Errorf("async recorder capacity must be positive: %d", capacity)
	}
	recorder := &AsyncRecorder{
		sink:  sink,
		queue: make(chan Request, capacity),
		done:  make(chan struct{}),
	}
	go recorder.run()
	return recorder, nil
}

func (r *AsyncRecorder) Record(event Request) error {
	r.stateMu.RLock()
	defer r.stateMu.RUnlock()
	if r.closed {
		r.rejectedClosed.Add(1)
		return ErrRecorderClosed
	}
	select {
	case r.queue <- event:
		r.enqueued.Add(1)
		return nil
	default:
		r.droppedQueueFull.Add(1)
		return ErrRecorderQueueFull
	}
}

func (r *AsyncRecorder) Stats() RecorderStats {
	return RecorderStats{
		Enqueued:         r.enqueued.Load(),
		Written:          r.written.Load(),
		DroppedQueueFull: r.droppedQueueFull.Load(),
		RejectedClosed:   r.rejectedClosed.Load(),
		WriteFailures:    r.writeFailures.Load(),
		QueueDepth:       len(r.queue),
		QueueCapacity:    cap(r.queue),
	}
}

// Shutdown stops admission and drains all admitted events in FIFO order. A
// deadline only bounds the caller's wait: the worker and sink are left intact
// so a later Shutdown call can observe completion safely.
func (r *AsyncRecorder) Shutdown(ctx context.Context) error {
	r.shutdownOnce.Do(func() {
		r.stateMu.Lock()
		r.closed = true
		close(r.queue)
		r.stateMu.Unlock()
	})
	select {
	case <-r.done:
		r.errMu.Lock()
		defer r.errMu.Unlock()
		return r.shutdownErr
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *AsyncRecorder) Close() error {
	return r.Shutdown(context.Background())
}

func (r *AsyncRecorder) run() {
	defer close(r.done)
	for event := range r.queue {
		if err := r.sink.Record(event); err != nil {
			r.writeFailures.Add(1)
			r.retainError(err)
			continue
		}
		r.written.Add(1)
	}
	if closer, ok := r.sink.(interface{ Close() error }); ok {
		r.retainError(closer.Close())
	}
}

func (r *AsyncRecorder) retainError(err error) {
	if err == nil {
		return
	}
	r.errMu.Lock()
	if r.shutdownErr == nil {
		r.shutdownErr = err
	}
	r.errMu.Unlock()
}
