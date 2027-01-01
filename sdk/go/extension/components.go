package extension

import "slices"

type ComponentScope string

const (
	ComponentScopeInstallation ComponentScope = "installation"
	ComponentScopeWorkspace    ComponentScope = "workspace"
	ComponentScopeSession      ComponentScope = "session"
	ComponentScopeClient       ComponentScope = "client"
	ComponentScopeFile         ComponentScope = "file"
	ComponentScopeToolResult   ComponentScope = "toolResult"
)

func (ComponentScope) JSONSchemaEnum() []string {
	return []string{string(ComponentScopeInstallation), string(ComponentScopeWorkspace), string(ComponentScopeSession), string(ComponentScopeClient), string(ComponentScopeFile), string(ComponentScopeToolResult)}
}

func (s ComponentScope) Valid() bool { return slices.Contains(s.JSONSchemaEnum(), string(s)) }

// A resource identifies a host-defined family of operations. A component
// supplies only its captured target when requesting a Use.
type ComponentResource string

const (
	ResourceFiles        ComponentResource = "files"
	ResourceChanges      ComponentResource = "changes"
	ResourceRepositories ComponentResource = "repositories"
	ResourceTasks        ComponentResource = "tasks"
	ResourceTaskSessions ComponentResource = "taskSessions"
)

func (ComponentResource) JSONSchemaEnum() []string {
	return []string{string(ResourceFiles), string(ResourceChanges), string(ResourceRepositories), string(ResourceTasks), string(ResourceTaskSessions)}
}

type ComponentPlacement string

const (
	ComponentPlacementWorkspaceChangesAction ComponentPlacement = "workspaceChangesAction"
	ComponentPlacementSessionSummary         ComponentPlacement = "sessionSummary"
	ComponentPlacementSharedClientEffect     ComponentPlacement = "sharedClientEffect"
	ComponentPlacementExport                 ComponentPlacement = "export"
	ComponentPlacementWorkspaceView          ComponentPlacement = "workspaceView"
	ComponentPlacementProjectView            ComponentPlacement = "projectView"
	ComponentPlacementSettingsPane           ComponentPlacement = "settingsPane"
	ComponentPlacementCustomThemeEditor      ComponentPlacement = "customThemeEditor"
	ComponentPlacementClientEffect           ComponentPlacement = "clientEffect"
	ComponentPlacementMessageAction          ComponentPlacement = "messageAction"
	ComponentPlacementComposerStatus         ComponentPlacement = "composerStatus"
	ComponentPlacementComposerToolbar        ComponentPlacement = "composerToolbar"
	ComponentPlacementGoalEditor             ComponentPlacement = "goalEditor"
	ComponentPlacementTranscriptRail         ComponentPlacement = "transcriptRail"
	ComponentPlacementTranscriptSearch       ComponentPlacement = "transcriptSearch"
	ComponentPlacementSessionAction          ComponentPlacement = "sessionAction"
	ComponentPlacementFileRenderer           ComponentPlacement = "fileRenderer"
	ComponentPlacementAssistantBlockRenderer ComponentPlacement = "assistantBlockRenderer"
	ComponentPlacementToolResultRenderer     ComponentPlacement = "toolResultRenderer"
)

func (ComponentPlacement) JSONSchemaEnum() []string {
	return []string{
		string(ComponentPlacementWorkspaceChangesAction), string(ComponentPlacementSharedClientEffect),
		string(ComponentPlacementSessionSummary),
		string(ComponentPlacementExport), string(ComponentPlacementWorkspaceView), string(ComponentPlacementProjectView),
		string(ComponentPlacementSettingsPane), string(ComponentPlacementCustomThemeEditor),
		string(ComponentPlacementClientEffect), string(ComponentPlacementMessageAction),
		string(ComponentPlacementComposerStatus), string(ComponentPlacementComposerToolbar), string(ComponentPlacementGoalEditor),
		string(ComponentPlacementTranscriptRail), string(ComponentPlacementTranscriptSearch),
		string(ComponentPlacementSessionAction), string(ComponentPlacementFileRenderer), string(ComponentPlacementToolResultRenderer),
		string(ComponentPlacementAssistantBlockRenderer),
	}
}

type RendererSelectorKind string

const (
	RendererBuiltInTool   RendererSelectorKind = "builtInTool"
	RendererPluginTool    RendererSelectorKind = "pluginTool"
	RendererResultShape   RendererSelectorKind = "resultShape"
	RendererFileExtension RendererSelectorKind = "fileExtension"
	RendererMarkdownFence RendererSelectorKind = "markdownFence"
)

func (RendererSelectorKind) JSONSchemaEnum() []string {
	return []string{string(RendererBuiltInTool), string(RendererPluginTool), string(RendererResultShape), string(RendererFileExtension), string(RendererMarkdownFence)}
}

type ResultShape string

const (
	ResultShapeSearch  ResultShape = "search"
	ResultShapePatch   ResultShape = "patch"
	ResultShapeCommand ResultShape = "command"
)

func (ResultShape) JSONSchemaEnum() []string {
	return []string{string(ResultShapeSearch), string(ResultShapePatch), string(ResultShapeCommand)}
}

func (s ResultShape) Valid() bool { return slices.Contains(s.JSONSchemaEnum(), string(s)) }
