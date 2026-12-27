package cmd

import (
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
	Interrupts []interruptJSON    `json:"requests,omitempty"`
}

type sessionPageRecord struct {
	Items      []sessionFrame `json:"items"`
	NextCursor string         `json:"nextCursor,omitzero"`
}

type sessionFrame struct {
	HistoryID            string            `json:"historyId"`
	ID                   string            `json:"id"`
	Title                string            `json:"title"`
	Status               string            `json:"status"`
	Provider             string            `json:"provider,omitzero"`
	Model                string            `json:"model,omitzero"`
	ReasoningEffort      string            `json:"reasoningEffort,omitzero"`
	Workspace            workspaceFrame    `json:"workspace"`
	CreatedAt            time.Time         `json:"createdAt,omitzero"`
	UpdatedAt            time.Time         `json:"updatedAt,omitzero"`
	LastActivityAt       time.Time         `json:"lastActivityAt,omitzero"`
	DefaultsVersion      string            `json:"defaultsVersion,omitzero"`
	DefaultMaxModelCalls int64             `json:"defaultMaxModelCalls,omitzero"`
	PreferencesVersion   string            `json:"preferencesVersion,omitzero"`
	Favorite             bool              `json:"favorite,omitzero"`
	Version              string            `json:"version"`
	Unresolved           []protocol.Effect `json:"unresolved,omitempty"`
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
	CreatedAt        time.Time `json:"createdAt,omitzero"`
	FinishedAt       time.Time `json:"finishedAt,omitzero"`

	Stopping   bool              `json:"stopping"`
	Recovering bool              `json:"recovering"`
	Outcome    *protocol.Outcome `json:"outcome,omitzero"`
	workJSON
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

func writeSessionSnapshotJSON(w io.Writer, snapshot conversation.View) error {
	record := sessionSnapshotRecord{
		Session:    encodeSession(snapshot.Session()),
		Transcript: make([]blockFrame, 0, len(snapshot.Items.Data)),
		Runs:       make([]runJSONFrame, 0, len(snapshot.Items.Runs)),
		Plan:       encodePlanSnapshot(snapshot.Info.Current.Plan),
		Interrupts: encodeInterrupts(snapshot.Interrupts),
	}
	for _, block := range snapshot.Transcript() {
		record.Transcript = append(record.Transcript, *encodeBlock(block))
	}
	for _, run := range snapshot.Items.Runs {
		record.Runs = append(record.Runs, encodeRun(run))
	}
	return writeJSONLine(w, record)
}

func encodeSession(session conversation.Session) sessionFrame {
	model := session.DefaultModel()
	return sessionFrame{HistoryID: session.HistoryID,
		ID: session.ID, Title: session.Title, Status: string(session.Activity),
		Provider: model.Provider, Model: model.Model, ReasoningEffort: model.ReasoningEffort,
		Workspace: workspaceFrame{
			Path: session.Workspace.Path, RepositoryRoot: session.Workspace.RepositoryRoot,
			Availability: string(session.Workspace.State),
		},
		CreatedAt: session.CreatedAt, UpdatedAt: session.UpdatedAt, LastActivityAt: session.LastActivityAt,
		DefaultsVersion: session.Defaults.Version, DefaultMaxModelCalls: session.Defaults.MaxModelCalls,
		PreferencesVersion: session.Preferences.Version, Favorite: session.Preferences.Favorite, Version: session.Version,
		Unresolved: session.Current.Unresolved,
	}
}

func writeRunPageJSON(w io.Writer, page protocol.Page[protocol.Run]) error {
	record := runPageRecord{Items: make([]runJSONFrame, 0, len(page.Data)), NextCursor: page.NextCursor}
	for _, run := range page.Data {
		record.Items = append(record.Items, encodeRun(run))
	}
	return writeJSONLine(w, record)
}

func encodeRun(run protocol.Run) runJSONFrame {
	var rootID string
	if run.ParentRunID != "" {
		rootID = run.RootRunID
	}
	encoded := runJSONFrame{
		ID: run.ID, SessionID: run.SessionID, HistoryID: run.HistoryID,
		SpawnedByBlockID: run.SpawnedByItemID,
		ParentRunID:      run.ParentRunID, RootRunID: rootID,
		Provider: run.Model.Provider, Model: run.Model.Model, ReasoningEffort: run.Model.ReasoningEffort,
		Status: string(run.Status), Stopping: run.Stopping, Recovering: run.Recovering,
		CreatedAt: run.CreatedAt, FinishedAt: run.FinishedAt,
		workJSON: encodeWork(run),
	}
	if run.Status == protocol.RunStatusFinished {
		encoded.Outcome = run.Outcome
	}
	return encoded
}
