package events

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

type gatedRecorder struct {
	started chan Request
	permit  chan struct{}
	mu      sync.Mutex
	events  []Request
}

func newGatedRecorder() *gatedRecorder {
	return &gatedRecorder{
		started: make(chan Request, 16),
		permit:  make(chan struct{}, 16),
	}
}

func (r *gatedRecorder) Record(event Request) error {
	r.started <- event
	<-r.permit
	r.mu.Lock()
	r.events = append(r.events, event)
	r.mu.Unlock()
	return nil
}

func (r *gatedRecorder) Events() []Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Request(nil), r.events...)
}

func TestAsyncRecorderBoundsQueueAndDrainsInOrder(t *testing.T) {
	sink := newGatedRecorder()
	recorder, err := NewAsyncRecorder(sink, 1)
	if err != nil {
		t.Fatal(err)
	}
	first := Request{RequestID: "first"}
	second := Request{RequestID: "second"}
	third := Request{RequestID: "third"}
	if err := recorder.Record(first); err != nil {
		t.Fatal(err)
	}
	select {
	case <-sink.started:
	case <-time.After(time.Second):
		t.Fatal("worker did not begin first write")
	}
	if err := recorder.Record(second); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	if err := recorder.Record(third); !errors.Is(err, ErrRecorderQueueFull) {
		t.Fatalf("third Record error = %v, want queue full", err)
	}
	if elapsed := time.Since(started); elapsed > 100*time.Millisecond {
		t.Fatalf("full-queue Record blocked for %s", elapsed)
	}
	stats := recorder.Stats()
	if stats.Enqueued != 2 || stats.DroppedQueueFull != 1 || stats.QueueDepth != 1 || stats.QueueCapacity != 1 {
		t.Fatalf("unexpected saturated stats: %+v", stats)
	}

	sink.permit <- struct{}{}
	select {
	case event := <-sink.started:
		if event.RequestID != second.RequestID {
			t.Fatalf("second write = %q", event.RequestID)
		}
	case <-time.After(time.Second):
		t.Fatal("worker did not begin second write")
	}
	sink.permit <- struct{}{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := recorder.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	got := sink.Events()
	if len(got) != 2 || got[0].RequestID != "first" || got[1].RequestID != "second" {
		t.Fatalf("drained events = %+v", got)
	}
	stats = recorder.Stats()
	if stats.Written != stats.Enqueued || stats.QueueDepth != 0 {
		t.Fatalf("unexpected drained stats: %+v", stats)
	}
}

type selectiveFailureRecorder struct {
	mu     sync.Mutex
	events []Request
}

func (r *selectiveFailureRecorder) Record(event Request) error {
	if event.RequestID == "fail" {
		return errors.New("synthetic sink failure")
	}
	r.mu.Lock()
	r.events = append(r.events, event)
	r.mu.Unlock()
	return nil
}

func TestAsyncRecorderContinuesAfterSinkFailure(t *testing.T) {
	sink := &selectiveFailureRecorder{}
	recorder, err := NewAsyncRecorder(sink, 4)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"before", "fail", "after"} {
		if err := recorder.Record(Request{RequestID: id}); err != nil {
			t.Fatal(err)
		}
	}
	if err := recorder.Shutdown(context.Background()); err == nil || err.Error() != "synthetic sink failure" {
		t.Fatalf("Shutdown error = %v", err)
	}
	stats := recorder.Stats()
	if stats.Enqueued != 3 || stats.Written != 2 || stats.WriteFailures != 1 {
		t.Fatalf("unexpected failure stats: %+v", stats)
	}
	got := sink.events
	if len(got) != 2 || got[0].RequestID != "before" || got[1].RequestID != "after" {
		t.Fatalf("successful writes = %+v", got)
	}
}

func TestAsyncRecorderShutdownDeadlineAndRetry(t *testing.T) {
	sink := newGatedRecorder()
	recorder, err := NewAsyncRecorder(sink, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := recorder.Record(Request{RequestID: "blocked"}); err != nil {
		t.Fatal(err)
	}
	<-sink.started
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := recorder.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Shutdown error = %v, want deadline", err)
	}
	if err := recorder.Record(Request{RequestID: "late"}); !errors.Is(err, ErrRecorderClosed) {
		t.Fatalf("Record after shutdown = %v, want closed", err)
	}
	sink.permit <- struct{}{}
	if err := recorder.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	stats := recorder.Stats()
	if stats.Written != 1 || stats.RejectedClosed != 1 {
		t.Fatalf("unexpected shutdown stats: %+v", stats)
	}
}

func TestAsyncRecorderRecordRacesShutdownWithoutPanic(t *testing.T) {
	recorder, err := NewAsyncRecorder(DiscardRecorder{}, 32)
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for worker := range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for sequence := range 1_000 {
				_ = recorder.Record(Request{RequestID: fmt.Sprintf("%d-%d", worker, sequence)})
			}
		}()
	}
	if err := recorder.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	workers.Wait()
}

func TestNewAsyncRecorderValidatesConfiguration(t *testing.T) {
	if _, err := NewAsyncRecorder(nil, 1); err == nil {
		t.Fatal("nil sink was accepted")
	}
	if _, err := NewAsyncRecorder(DiscardRecorder{}, 0); err == nil {
		t.Fatal("zero capacity was accepted")
	}
}
