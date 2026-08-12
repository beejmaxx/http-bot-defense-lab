package events

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type failingRecorder struct {
	err error
}

func (r failingRecorder) Record(Request) error { return r.err }

func TestMultiRecorderContinuesAfterFailure(t *testing.T) {
	wantErr := errors.New("first sink failed")
	memory := &MemoryRecorder{}
	recorder := NewMultiRecorder(failingRecorder{err: wantErr}, memory)
	event := Request{RequestID: "request-1"}

	err := recorder.Record(event)
	if !errors.Is(err, wantErr) {
		t.Fatalf("Record error = %v", err)
	}
	got := memory.Events()
	if len(got) != 1 || got[0].RequestID != event.RequestID {
		t.Fatalf("later recorder did not receive event: %+v", got)
	}
}

func TestExpectedRecorderRejectionRequiresEveryJoinedErrorToBeExpected(t *testing.T) {
	wrappedQueueFull := errors.New("unexpected")
	if !IsExpectedRecorderRejection(errors.Join(ErrRecorderQueueFull, ErrRecorderClosed)) {
		t.Fatal("expected joined bounded rejections to be recognized")
	}
	if IsExpectedRecorderRejection(errors.Join(ErrRecorderQueueFull, wrappedQueueFull)) {
		t.Fatal("unexpected joined failure was hidden by queue-full error")
	}
}

func TestJSONLRecorderFlushesSuccessfulRecord(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	recorder, err := NewJSONLRecorder(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := recorder.Record(Request{RequestID: "request-visible"}); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(contents) == 0 {
		t.Fatal("successful Record was not visible before Close")
	}
	if err := recorder.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestJSONLRecorderAppendsAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.jsonl")
	for _, requestID := range []string{"first", "second"} {
		recorder, err := NewJSONLRecorder(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := recorder.Record(Request{RequestID: requestID}); err != nil {
			t.Fatal(err)
		}
		if err := recorder.Close(); err != nil {
			t.Fatal(err)
		}
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(contents, []byte(`"request_id":"first"`)) ||
		!bytes.Contains(contents, []byte(`"request_id":"second"`)) {
		t.Fatalf("recorder truncated a prior run: %s", contents)
	}
}
