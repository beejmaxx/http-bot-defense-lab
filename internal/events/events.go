package events

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Decision struct {
	Version string   `json:"version,omitempty"`
	Action  string   `json:"action"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons,omitempty"`
}

// Request is the server-observable, privacy-minimized audit contract.
// It intentionally contains no simulator label.
type Request struct {
	RequestID      string    `json:"request_id"`
	ObservationID  string    `json:"observation_id,omitempty"`
	At             time.Time `json:"at"`
	AccountID      string    `json:"account_id"`
	SessionID      string    `json:"session_id"`
	DeviceID       string    `json:"device_id"`
	NetworkID      string    `json:"network_id"`
	Method         string    `json:"method"`
	Endpoint       string    `json:"endpoint"`
	TargetID       string    `json:"target_id,omitempty"`
	Side           string    `json:"side,omitempty"`
	Status         int       `json:"status"`
	LatencyMicros  int64     `json:"latency_micros"`
	Decision       Decision  `json:"decision"`
	ShadowDecision *Decision `json:"shadow_decision,omitempty"`
}

type Truth struct {
	AccountID string `json:"account_id"`
	Class     string `json:"class"`
	Profile   string `json:"profile"`
}

type Recorder interface {
	Record(Request) error
}

// IsExpectedRecorderRejection reports whether every component of err is a
// bounded-boundary rejection already represented by recorder counters.
func IsExpectedRecorderRejection(err error) bool {
	if err == nil {
		return false
	}
	if err == ErrRecorderQueueFull || err == ErrRecorderClosed {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		children := joined.Unwrap()
		if len(children) == 0 {
			return false
		}
		for _, child := range children {
			if !IsExpectedRecorderRejection(child) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return IsExpectedRecorderRejection(wrapped.Unwrap())
	}
	return false
}

type DiscardRecorder struct{}

func (DiscardRecorder) Record(Request) error { return nil }

type MemoryRecorder struct {
	mu     sync.RWMutex
	events []Request
}

func (r *MemoryRecorder) Record(event Request) error {
	r.mu.Lock()
	r.events = append(r.events, event)
	r.mu.Unlock()
	return nil
}

func (r *MemoryRecorder) Events() []Request {
	r.mu.RLock()
	defer r.mu.RUnlock()
	result := make([]Request, len(r.events))
	copy(result, r.events)
	return result
}

type MultiRecorder struct {
	recorders []Recorder
}

func NewMultiRecorder(recorders ...Recorder) *MultiRecorder {
	return &MultiRecorder{recorders: recorders}
}

func (r *MultiRecorder) Record(event Request) error {
	var failures []error
	for _, recorder := range r.recorders {
		if err := recorder.Record(event); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

type JSONLRecorder struct {
	mu sync.Mutex
	w  *bufio.Writer
	f  *os.File
}

func NewJSONLRecorder(path string) (*JSONLRecorder, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("create event directory: %w", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("create event file: %w", err)
	}
	return &JSONLRecorder{w: bufio.NewWriter(f), f: f}, nil
}

func (r *JSONLRecorder) Record(event Request) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := json.NewEncoder(r.w).Encode(event); err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	if err := r.w.Flush(); err != nil {
		return fmt.Errorf("flush event: %w", err)
	}
	return nil
}

func (r *JSONLRecorder) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.w.Flush(); err != nil {
		_ = r.f.Close()
		return err
	}
	return r.f.Close()
}

func WriteTruth(path string, truth []Truth) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create truth directory: %w", err)
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create truth file: %w", err)
	}
	defer f.Close()
	encoder := json.NewEncoder(f)
	for _, item := range truth {
		if err := encoder.Encode(item); err != nil {
			return fmt.Errorf("encode truth: %w", err)
		}
	}
	return nil
}

func ReadRequests(reader io.Reader) ([]Request, error) {
	decoder := json.NewDecoder(reader)
	var result []Request
	for {
		var item Request
		if err := decoder.Decode(&item); err != nil {
			if err == io.EOF {
				return result, nil
			}
			return nil, fmt.Errorf("decode request: %w", err)
		}
		result = append(result, item)
	}
}

func ReadTruth(reader io.Reader) ([]Truth, error) {
	decoder := json.NewDecoder(reader)
	var result []Truth
	for {
		var item Truth
		if err := decoder.Decode(&item); err != nil {
			if err == io.EOF {
				return result, nil
			}
			return nil, fmt.Errorf("decode truth: %w", err)
		}
		result = append(result, item)
	}
}
