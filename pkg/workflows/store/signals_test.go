package store_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/render-oss/cli/pkg/workflows/store"
	"github.com/stretchr/testify/require"
)

func TestSignalStoreDeliver(t *testing.T) {
	s := store.NewSignalStore()

	first, err := s.Deliver("trn-1", "approval", json.RawMessage(`{ "ok": true }`))
	require.NoError(t, err)
	require.NotEmpty(t, first.ID)
	require.Equal(t, "approval", first.Channel)
	require.Equal(t, `{"ok":true}`, string(first.Payload), "payload is stored compacted")

	second, err := s.Deliver("trn-1", "approval", nil)
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID)
	require.Nil(t, second.Payload)

	_, err = s.Deliver("trn-1", "other", json.RawMessage(`1`))
	require.NoError(t, err)
	_, err = s.Deliver("trn-2", "approval", json.RawMessage(`2`))
	require.NoError(t, err)

	require.Equal(t, []store.Signal{first, second}, s.Pending("trn-1", "approval"))
	require.Len(t, s.Pending("trn-1", "other"), 1)
	require.Empty(t, s.Pending("trn-1", "missing"))
	require.Empty(t, s.Pending("trn-3", "approval"))
}

func TestSignalStoreNullPayloadIsNoValue(t *testing.T) {
	s := store.NewSignalStore()

	for _, payload := range []string{"", "  ", "null", " null "} {
		sig, err := s.Deliver("trn-1", "wake", json.RawMessage(payload))
		require.NoError(t, err, payload)
		require.Nil(t, sig.Payload, payload)
	}
}

func TestSignalStorePayloadValidation(t *testing.T) {
	s := store.NewSignalStore()

	// The limit applies after whitespace is removed.
	padding := strings.Repeat(" ", store.MaxSignalPayloadBytes)
	atLimit := `"` + strings.Repeat("a", store.MaxSignalPayloadBytes-2) + `"`

	tests := []struct {
		name    string
		payload string
		wantErr error
	}{
		{name: "invalid JSON", payload: `{nope`, wantErr: store.ErrSignalPayloadInvalid},
		{name: "invalid UTF-8", payload: "\"\xff\"", wantErr: store.ErrSignalPayloadNotUTF8},
		{name: "too large", payload: `"` + strings.Repeat("a", store.MaxSignalPayloadBytes) + `"`, wantErr: store.ErrSignalPayloadTooLarge},
		{name: "whitespace does not count", payload: padding + atLimit},
	}
	accepted := 0
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := s.Deliver("trn-1", "ch", json.RawMessage(tt.payload))
			if tt.wantErr == nil {
				require.NoError(t, err)
				accepted++
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}

	require.Len(t, s.Pending("trn-1", "ch"), accepted, "rejected signals are not queued")
}

func TestSignalStoreChannelValidation(t *testing.T) {
	s := store.NewSignalStore()

	for _, channel := range []string{"approval", "a b.c_d-e", "A1", strings.Repeat("a", 128)} {
		_, err := s.Deliver("trn-1", channel, nil)
		require.NoError(t, err, channel)
	}
	for _, channel := range []string{"", "a/b", "new\nline", "naïve", strings.Repeat("a", 129)} {
		_, err := s.Deliver("trn-1", channel, nil)
		require.ErrorIs(t, err, store.ErrSignalChannelInvalid, channel)
	}
}
