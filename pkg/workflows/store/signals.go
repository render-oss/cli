package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sync"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxSignalPayloadBytes is the largest signal payload accepted, measured with
// insignificant whitespace removed.
const MaxSignalPayloadBytes = 250 * 1024

// signalChannelPattern matches the channel names the platform accepts.
var signalChannelPattern = regexp.MustCompile(`^[A-Za-z0-9 ._-]{1,128}$`)

var (
	// ErrSignalChannelInvalid is returned for a channel name the platform
	// would reject.
	ErrSignalChannelInvalid = errors.New("signal channel must be 1 to 128 letters, digits, spaces, '.', '_' or '-'")
	// ErrSignalPayloadTooLarge is returned when the payload exceeds
	// MaxSignalPayloadBytes.
	ErrSignalPayloadTooLarge = fmt.Errorf("signal payload exceeds %d bytes", MaxSignalPayloadBytes)
	// ErrSignalPayloadInvalid is returned when the payload isn't valid JSON.
	ErrSignalPayloadInvalid = errors.New("signal payload must be valid JSON")
	// ErrSignalPayloadNotUTF8 is returned when the payload isn't valid UTF-8.
	ErrSignalPayloadNotUTF8 = errors.New("signal payload must be valid UTF-8")
)

// ValidateSignal reports whether a signal's channel and payload are acceptable,
// so callers can reject a bad request before looking at the run.
func ValidateSignal(channel string, payload json.RawMessage) error {
	if err := ValidateSignalChannel(channel); err != nil {
		return err
	}
	_, err := normalizeSignalPayload(payload)
	return err
}

// ValidateSignalChannel reports whether name is an acceptable channel name.
func ValidateSignalChannel(name string) error {
	if !signalChannelPattern.MatchString(name) {
		return ErrSignalChannelInvalid
	}
	return nil
}

// Signal is a message delivered to a workflow run on a named channel.
type Signal struct {
	ID      string
	Channel string
	Payload json.RawMessage // nil when the signal carries no value
}

// SignalStore holds the signals delivered to workflow runs.
type SignalStore struct {
	// signals is keyed by run ID. The store doesn't know about runs, so callers
	// check that the target run exists and can receive signals.
	signals map[string][]Signal

	mu sync.Mutex
}

func NewSignalStore() *SignalStore {
	return &SignalStore{signals: make(map[string][]Signal)}
}

// Deliver queues a signal on a channel of a run. A nil, empty or JSON null
// payload queues a signal with no value.
func (s *SignalStore) Deliver(flowRunID, channel string, payload json.RawMessage) (Signal, error) {
	if err := ValidateSignalChannel(channel); err != nil {
		return Signal{}, err
	}
	payload, err := normalizeSignalPayload(payload)
	if err != nil {
		return Signal{}, err
	}

	id, err := uuid.NewV7()
	if err != nil {
		return Signal{}, fmt.Errorf("generate signal id: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	sig := Signal{ID: id.String(), Channel: channel, Payload: payload}
	s.signals[flowRunID] = append(s.signals[flowRunID], sig)
	return sig, nil
}

// Pending returns the signals received on a channel of a run, oldest first.
// Signals are kept for the life of the run.
func (s *SignalStore) Pending(flowRunID, channel string) []Signal {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out []Signal
	for _, sig := range s.signals[flowRunID] {
		if sig.Channel == channel {
			out = append(out, sig)
		}
	}
	return slices.Clone(out)
}

// normalizeSignalPayload validates a payload and returns it compacted. A nil
// result means the signal has no value.
func normalizeSignalPayload(payload json.RawMessage) (json.RawMessage, error) {
	if !utf8.Valid(payload) {
		return nil, ErrSignalPayloadNotUTF8
	}
	if len(bytes.TrimSpace(payload)) == 0 {
		return nil, nil
	}
	// Compacting before the size check makes the limit ignore insignificant
	// whitespace, like the platform does.
	var compact bytes.Buffer
	if err := json.Compact(&compact, payload); err != nil {
		return nil, ErrSignalPayloadInvalid
	}
	// JSON null is the same as sending no payload.
	if compact.String() == "null" {
		return nil, nil
	}
	if compact.Len() > MaxSignalPayloadBytes {
		return nil, ErrSignalPayloadTooLarge
	}
	return compact.Bytes(), nil
}
