package extension

import "slices"

type TerminalHostAction string

const (
	TerminalRecordFeedback TerminalHostAction = "recordFeedback"
	TerminalImportSession  TerminalHostAction = "importSession"
	TerminalExportSession  TerminalHostAction = "exportSession"
	TerminalShowContext    TerminalHostAction = "showContext"
	TerminalCompactSession TerminalHostAction = "compactSession"
)

func (TerminalHostAction) JSONSchemaEnum() []string {
	return []string{
		string(TerminalRecordFeedback), string(TerminalImportSession), string(TerminalExportSession),
		string(TerminalShowContext), string(TerminalCompactSession),
	}
}

type TerminalActionTarget string

const (
	TerminalActionView TerminalActionTarget = "view"
	TerminalActionRow  TerminalActionTarget = "row"
)

func (TerminalActionTarget) JSONSchemaEnum() []string {
	return []string{string(TerminalActionView), string(TerminalActionRow)}
}

func (t TerminalActionTarget) Valid() bool { return slices.Contains(t.JSONSchemaEnum(), string(t)) }

type TerminalBindingSource string

const (
	TerminalBindingValue   TerminalBindingSource = "value"
	TerminalBindingRow     TerminalBindingSource = "row"
	TerminalBindingContext TerminalBindingSource = "context"
	TerminalBindingForm    TerminalBindingSource = "form"
)

func (TerminalBindingSource) JSONSchemaEnum() []string {
	return []string{string(TerminalBindingValue), string(TerminalBindingRow), string(TerminalBindingContext), string(TerminalBindingForm)}
}

func (s TerminalBindingSource) Valid() bool { return slices.Contains(s.JSONSchemaEnum(), string(s)) }

type TerminalContext string

const (
	TerminalContextWorkspace   TerminalContext = "workspace"
	TerminalContextWorkspaceID TerminalContext = "workspaceId"
	TerminalContextTimeZone    TerminalContext = "timeZone"
)

func (TerminalContext) JSONSchemaEnum() []string {
	return []string{string(TerminalContextWorkspace), string(TerminalContextWorkspaceID), string(TerminalContextTimeZone)}
}

func (c TerminalContext) Valid() bool { return slices.Contains(c.JSONSchemaEnum(), string(c)) }

type TerminalFormKind string

const (
	TerminalFormText      TerminalFormKind = "text"
	TerminalFormInteger   TerminalFormKind = "integer"
	TerminalFormNumber    TerminalFormKind = "number"
	TerminalFormBoolean   TerminalFormKind = "boolean"
	TerminalFormChoice    TerminalFormKind = "choice"
	TerminalFormWorkspace TerminalFormKind = "workspace"
)

func (TerminalFormKind) JSONSchemaEnum() []string {
	return []string{string(TerminalFormText), string(TerminalFormInteger), string(TerminalFormNumber), string(TerminalFormBoolean), string(TerminalFormChoice), string(TerminalFormWorkspace)}
}
