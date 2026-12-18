package orchestrator

import (
	"errors"
	"fmt"

	"github.com/klauspost/compress/zstd"

	"github.com/render-oss/cli/pkg/workflows/taskserver"
)

// Payload serializers. Only inline step input and output may be zstd; the
// server stores and echoes the bytes as sent, and decodes them only to show.
const (
	jsonSerializer     int32 = 1
	jsonZstdSerializer int32 = 2
)

// inlinePayloadData returns an SDK payload's bytes. Storage URLs are
// server-owned, so the SDK never sends one.
func inlinePayloadData(p *taskserver.Payload) ([]byte, error) {
	if p.Url != nil {
		return nil, errors.New("payload url must not be supplied")
	}
	if err := checkSerializer(p.Serializer); err != nil {
		return nil, err
	}
	var data []byte
	if p.Data != nil {
		data = *p.Data
	}
	return data, nil
}

// checkSerializer rejects a serializer the SDK couldn't decode on replay.
func checkSerializer(serializer int32) error {
	// Local dev trusts the SDK to encode a payload as its serializer says;
	// renderd's frame and size checks aren't mirrored here.
	if serializer != jsonSerializer && serializer != jsonZstdSerializer {
		return fmt.Errorf("unsupported payload serializer %d", serializer)
	}
	return nil
}

// stepResult is a completed step's outcome, as /step-inline/complete and
// /wait echo it.
func stepResult(step taskserver.StepRecord) *taskserver.StepResult {
	return &taskserver.StepResult{Output: step.Output, OutputSerializer: step.OutputSerializer, Error: step.Error}
}

// maxDisplayDecodedBytes caps how far a compressed payload may expand when
// it's decoded for display.
const maxDisplayDecodedBytes = 64 << 20

// displayPayload returns a payload's JSON for display, decompressing zstd.
func displayPayload(data []byte, serializer *int32) ([]byte, error) {
	if serializer == nil || *serializer != jsonZstdSerializer {
		return data, nil
	}
	// A fresh single-threaded decoder per call: this only backs display, so
	// it isn't worth keeping a pooled decoder's goroutines alive.
	decoder, err := zstd.NewReader(nil,
		zstd.WithDecoderConcurrency(1),
		zstd.WithDecoderMaxMemory(maxDisplayDecodedBytes),
	)
	if err != nil {
		return nil, err
	}
	defer decoder.Close()
	return decoder.DecodeAll(data, nil)
}
