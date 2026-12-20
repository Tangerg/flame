package cmd

import (
	"fmt"
	"io"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
)

type sessionSnapshotRecord struct {
	Session    sessionFrame       `json:"session"`
	Transcript []blockFrame       `json:"transcript"`
	Runs       []runJSONFrame     `json:"runs"`
	Plan       *planSnapshotFrame `json:"plan,omitzero"`
	Interrupts []interruptJSON    `json:"interrupts,omitempty"`
}

type sessionPageRecord struct {
	Items      []sessionFrame `json:"items"`
	NextCursor string         `json:"nextCursor,omitzero"`
}

type sessionFrame struct {
	HistoryID            string         `json:"historyId"`
	ID                   string         `json:"id"`
	Title                string         `json:"title"`
	Status               string         `json:"status"`
	Provider             string         `json:"provider"`
	Model                string         `json:"model,omitzero"`
	ReasoningEffort      string         `json:"reasoningEffort,omitzero"`
	Workspace            workspaceFrame `json:"workspace"`
	CreatedAt            time.Time      `json:"createdAt,omitzero"`
	UpdatedAt            time.Time      `json:"updatedAt,omitzero"`
	DefaultsVersion      string         `json:"defaultsVersion"`
	DefaultMaxModelCalls int64          `json:"defaultMaxModelCalls,omitzero"`
	PreferencesVersion   string         `json:"preferencesVersion"`
	Favorite             bool           `json:"favorite,omitzero"`
	Version              string         `json:"version"`
}

type workspaceFrame struct {
	Path           string `json:"path"`
	RepositoryRoot string `json:"repositoryRoot"`
	Availability   string `json:"availability"`
}

type runJSONFrame struct {
	HistoryID        string    `json:"historyId,omitzero"`
	ID               string    `json:"id"`
	SessionID        string    `json:"sessionId"`
	SpawnedByBlockID string    `json:"spawnedByBlockId,omitzero"`
	ParentRunID      string    `json:"parentRunId,omitzero"`
	RootRunID        string    `json:"rootRunId,omitzero"`
	Provider         string    `json:"provider,omitzero"`
	Model            string    `json:"model,omitzero"`
	ReasoningEffort  string    `json:"reasoningEffort,omitzero"`
	Status           string    `json:"status"`
	ActiveSegmentID  string    `json:"activeSegmentId,omitzero"`
	CreatedAt        time.Time `json:"createdAt,omitzero"`
	FinishedAt       time.Time `json:"finishedAt,omitzero"`

	ContextTokens int64            `json:"contextTokens,omitzero"`
	Outcome       *outcomeJSON     `json:"outcome,omitzero"`
	Usage         usageJSON        `json:"usage"`
	Capabilities  *runContractJSON `json:"capabilities,omitzero"`
}

type runContractJSON struct {
	RequiredFeatures []string `json:"requiredFeatures"`
	InterruptTypes   []string `json:"interruptTypes"`
}

type planSnapshotFrame struct {
	Version string      `json:"version"`
	Items   []planFrame `json:"items"`
}

func encodePlanSnapshot(plan *protocol.Plan) *planSnapshotFrame {
	if plan == nil {
		return nil
	}
	return &planSnapshotFrame{Version: plan.Version, Items: encodePlan(plan.Steps)}
}

type runPageRecord struct {
	Items      []runJSONFrame `json:"items"`
	NextCursor string         `json:"nextCursor,omitzero"`
}

func writeSessionJSON(w io.Writer, session conversation.Session) error {
	return writeJSONLine(w, encodeSession(session))
}

func writeSessionPageJSON(w io.Writer, page conversation.SessionPage) error {
	record := sessionPageRecord{Items: make([]sessionFrame, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, session := range page.Items {
		record.Items = append(record.Items, encodeSession(session))
	}
	return writeJSONLine(w, record)
}

func writeSessionSnapshotJSON(w io.Writer, snapshot conversation.SessionSnapshot) error {
	if err := snapshot.Validate(); err != nil {
		return fmt.Errorf("render session snapshot: %w", err)
	}
	record := sessionSnapshotRecord{
		Session:    encodeSession(snapshot.Session),
		Transcript: make([]blockFrame, 0, len(snapshot.Transcript)),
		Runs:       make([]runJSONFrame, 0, len(snapshot.Runs)),
		Plan:       encodePlanSnapshot(snapshot.Plan),
		Interrupts: encodeInterrupts(snapshot.Interrupts),
	}
	for _, block := range snapshot.Transcript {
		record.Transcript = append(record.Transcript, *encodeBlock(block))
	}
	for _, run := range snapshot.Runs {
		record.Runs = append(record.Runs, encodeRun(run))
	}
	return writeJSONLine(w, record)
}

func encodeSession(session conversation.Session) sessionFrame {
	return sessionFrame{HistoryID: session.HistoryID,
		ID: session.ID, Title: session.Title, Status: string(session.Status),
		Provider: session.Provider, Model: session.Model, ReasoningEffort: session.ReasoningEffort,
		Workspace: workspaceFrame{
			Path: session.Workspace.Path, RepositoryRoot: session.Workspace.RepositoryRoot,
			Availability: string(session.Workspace.State),
		},
		CreatedAt: session.CreatedAt, UpdatedAt: session.UpdatedAt,
		DefaultsVersion: session.DefaultsVersion, DefaultMaxModelCalls: session.DefaultMaxModelCalls,
		PreferencesVersion: session.PreferencesVersion, Favorite: session.Favorite, Version: session.Version,
	}
}

func writeRunPageJSON(w io.Writer, page conversation.RunPage) error {
	if err := page.Validate(); err != nil {
		return fmt.Errorf("render run page: %w", err)
	}
	record := runPageRecord{Items: make([]runJSONFrame, 0, len(page.Items)), NextCursor: page.NextCursor}
	for _, run := range page.Items {
		record.Items = append(record.Items, encodeRun(run))
	}
	return writeJSONLine(w, record)
}

func encodeRun(run conversation.Run) runJSONFrame {
	encoded := runJSONFrame{
		ID: run.ID, SessionID: run.SessionID, HistoryID: run.HistoryID,
		SpawnedByBlockID: run.Lineage.SpawnedByBlockID(),
		ParentRunID:      run.Lineage.ParentRunID(), RootRunID: run.Lineage.RootRunID(),
		Provider: run.Provider, Model: run.Model, ReasoningEffort: run.ReasoningEffort,
		Status: string(run.Status), ActiveSegmentID: run.ActiveSegmentID,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt,
		ContextTokens: run.ContextTokens, Usage: *encodeUsage(run.Usage),
	}
	if run.Status == protocol.RunStatusFinished {
		encoded.Outcome = encodeOutcome(run.Outcome)
	}
	if run.Capabilities != nil {
		encoded.Capabilities = &runContractJSON{
			RequiredFeatures: make([]string, len(run.Capabilities.RequiredFeatures)),
			InterruptTypes:   make([]string, len(run.Capabilities.InterruptTypes)),
		}
		for index, feature := range run.Capabilities.RequiredFeatures {
			encoded.Capabilities.RequiredFeatures[index] = string(feature)
		}
		for index, kind := range run.Capabilities.InterruptTypes {
			encoded.Capabilities.InterruptTypes[index] = string(kind)
		}
	}
	return encoded
}
