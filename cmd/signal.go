package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/render-oss/cli/pkg/client"
	workflows "github.com/render-oss/cli/pkg/client/workflows"
	"github.com/render-oss/cli/pkg/command"
	"github.com/render-oss/cli/pkg/dependencies"
	"github.com/render-oss/cli/pkg/flowrun"
	"github.com/render-oss/cli/pkg/text"
)

func newSignalsCmd(children ...*cobra.Command) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "signals",
		Short: "Send signals to flow runs",
	}
	cmd.AddCommand(children...)
	return cmd
}

// SignalSendInput is the raw command input parsed from Cobra flags for
// `render workflows signals send`.
type SignalSendInput struct {
	FlowRunID   string `cli:"arg:0"`
	Channel     string `cli:"arg:1"`
	Payload     string `cli:"payload"`
	PayloadFile string `cli:"payload-file"`
	Local       bool   `cli:"local"`
	Port        int    `cli:"port"`
}

func newSignalSendCmd(deps *dependencies.Dependencies) *cobra.Command {
	cmd := &cobra.Command{
		Use:          "send <flowRunID> <channelName>",
		Short:        "Send a signal to an active flow run",
		Args:         cobra.ExactArgs(2),
		SilenceUsage: true,
		Long: `Send a signal to an active flow run on the given channel.

The flow receives the signal's payload when it waits on that channel. The
payload is any JSON value, up to 250 KB. Provide it inline with --payload or
load it from a file with --payload-file. Without either, the signal has no
payload.

Signals can only be sent to flow runs that haven't finished.

Use --local to send the signal to a run in the local workflow development
server (see 'render workflows dev').`,
		Example: `  # Send a signal with a JSON payload
  render workflows signals send frn-1234 approval --payload='{"approved": true}'

  # Send a signal with a payload from a file
  render workflows signals send frn-1234 approval --payload-file=approval.json

  # Send a signal with no payload
  render workflows signals send frn-1234 wake-up

  # Send a signal to a run in the local dev server
  render workflows signals send --local trn-1234 approval --payload='{"approved": true}'`,
	}

	cmd.Flags().String("payload", "", "Signal payload as JSON")
	cmd.Flags().String("payload-file", "", "Read the signal payload from a JSON file path")
	cmd.MarkFlagsMutuallyExclusive("payload", "payload-file")
	_ = cmd.MarkFlagFilename("payload-file")
	addLocalServerFlags(cmd)
	setAllFlagPlaceholders(cmd, map[string]string{
		"payload":      "JSON",
		"payload-file": "PATH",
		"port":         "PORT",
	})

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		command.DefaultFormatNonInteractive(cmd)

		var input SignalSendInput
		if err := command.ParseCommand(cmd, args, &input); err != nil {
			return err
		}
		payload, err := input.payload(cmd)
		if err != nil {
			return err
		}

		repo := deps.FlowRunRepo()
		if input.Local {
			localClient, err := client.NewLocalClient(input.Port)
			if err != nil {
				return fmt.Errorf("failed to create local client: %w", err)
			}
			repo = flowrun.NewRepo(localClient)
		}

		_, err = command.NonInteractive(cmd, func() (*workflows.FlowRunSignal, error) {
			return repo.DeliverFlowRunSignal(cmd.Context(), input.FlowRunID, input.Channel, payload)
		}, func(sig *workflows.FlowRunSignal) string {
			return text.FormatStringF("Sent signal %s on channel %s to flow run %s", sig.Id, sig.ChannelName, sig.FlowRunId)
		})
		return err
	}

	return cmd
}

// payload returns the signal payload from --payload or --payload-file, or nil
// when neither is set. It's validated here so bad JSON never reaches the API.
func (in SignalSendInput) payload(cmd *cobra.Command) (*json.RawMessage, error) {
	raw, flag := in.Payload, "--payload"
	if cmd.Flags().Changed("payload-file") {
		path, err := command.ExpandPath(in.PayloadFile)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve payload file path: %w", err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read payload file: %w", err)
		}
		raw, flag = string(content), "--payload-file"
	} else if !cmd.Flags().Changed("payload") {
		return nil, nil
	}

	if !json.Valid([]byte(raw)) {
		return nil, fmt.Errorf("%s must be valid JSON", flag)
	}
	msg := json.RawMessage(raw)
	return &msg, nil
}
