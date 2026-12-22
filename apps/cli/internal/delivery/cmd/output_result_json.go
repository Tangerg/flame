package cmd

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type resultPhase uint8

const (
	resultPending resultPhase = iota
	resultStarted
	resultClosed
)

type resultJSONRenderer struct {
	out   io.Writer
	err   error
	phase resultPhase
	scope outputRunScope
	frame resultFrame
}

type resultFrame struct {
	Type       recordType            `json:"type"`
	Status     string                `json:"status"`
	Stopping   bool                  `json:"stopping"`
	Recovering bool                  `json:"recovering"`
	RunID      string                `json:"runId"`
	SessionID  string                `json:"sessionId"`
	Text       string                `json:"text,omitzero"`
	Images     []imageFrame          `json:"images,omitzero"`
	Options    *runOptionsJSON       `json:"options,omitzero"`
	Interrupts []interruptJSON       `json:"requests,omitzero"`
	Outcome    *conversation.Outcome `json:"outcome,omitzero"`
	Usage      *usageJSON            `json:"usage,omitzero"`
}

func newResultJSONRenderer(w io.Writer) *resultJSONRenderer {
	return &resultJSONRenderer{out: w}
}

func (r *resultJSONRenderer) Begin(run conversation.Run, options authoring.RunOptions) error {
	if r.err != nil {
		return r.err
	}
	if r.phase == resultClosed {
		r.err = errors.New("begin result after close")
		return r.err
	}
	if err := run.Validate(); err != nil {
		r.err = fmt.Errorf("begin result: %w", err)
		return r.err
	}
	if err := r.scope.bind(run); err != nil {
		r.err = fmt.Errorf("begin result: %w", err)
		return r.err
	}
	r.phase = resultStarted
	r.frame = resultFrame{
		Type: recordResult, Status: string(protocol.RunStatusRunning), RunID: run.ID, Stopping: run.Stopping, Recovering: run.Recovering,
		SessionID: run.SessionID, Options: encodeRunOptions(options),
	}
	return nil
}

func (r *resultJSONRenderer) Update(update conversation.SessionUpdate) error {
	if update.Snapshot == nil {
		return nil
	}
	snapshot := *update.Snapshot
	if r.err != nil {
		return r.err
	}
	if r.phase == resultClosed {
		r.err = errors.New("reconcile result after close")
		return r.err
	}
	if err := snapshot.Validate(); err != nil {
		r.err = fmt.Errorf("reconcile result snapshot: %w", err)
		return r.err
	}
	r.phase = resultStarted
	var text []string
	r.frame.Images = nil
	target, err := resolveSnapshotRun(snapshot, r.frame.RunID)
	if err != nil {
		r.err = fmt.Errorf("render result snapshot: %w", err)
		return r.err
	}
	targetRunID := target.ID
	if err := r.scope.restore(snapshot, targetRunID); err != nil {
		r.err = fmt.Errorf("render result snapshot: %w", err)
		return r.err
	}
	for _, block := range snapshot.Transcript {
		if block.RunID == targetRunID && block.Status != conversation.BlockStatusRunning && block.Kind == conversation.BlockAssistant {
			if block.Text != "" {
				text = append(text, block.Text)
			}
			r.appendImages(block.Images)
		}
	}
	r.frame.Text = strings.Join(text, "\n\n")
	r.frame.RunID = targetRunID
	r.frame.SessionID = snapshot.Session.ID
	r.frame.Status = string(target.Status)
	r.frame.Stopping, r.frame.Recovering = target.Stopping, target.Recovering
	r.frame.Interrupts = nil
	r.frame.Outcome = nil
	r.frame.Usage = encodeUsage(target.Usage)
	switch target.Status {
	case protocol.RunStatusWaiting:
		r.frame.Interrupts = encodeInterrupts(snapshot.Interrupts)
	case protocol.RunStatusFinished:
		r.frame.Outcome = new(target.Outcome.Clone())
	}
	return nil
}

func (r *resultJSONRenderer) appendImages(images []conversation.InlineImage) {
	for _, image := range images {
		r.frame.Images = append(r.frame.Images, imageFrame{
			ID: image.ID, Name: image.Name, MIMEType: image.MIMEType,
			Data: image.Data, Size: int64(len(image.Data)),
		})
	}
}

func (r *resultJSONRenderer) Close() error {
	if r.phase == resultClosed {
		return r.err
	}
	started := r.phase == resultStarted
	r.phase = resultClosed
	if r.err != nil || !started {
		return r.err
	}

	r.err = writeJSONLine(r.out, r.frame)
	return r.err
}
