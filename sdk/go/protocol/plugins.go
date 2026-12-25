package protocol

import (
	"encoding/json/jsontext"

	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/extension"

	frame "github.com/Tangerg/frame/sdk/go"
	framecall "github.com/Tangerg/frame/sdk/go/call"
)

type InvocationTarget struct {
	Source    Source           `json:"source"`
	Operation string           `json:"operation"`
	Target    framecall.Target `json:"target"`
}
type CallPluginRequest struct {
	InvocationTarget
	Input jsontext.Value `json:"input"`
}
type PluginOutput struct {
	Output jsontext.Value `json:"output"`
}
type PluginStart struct {
	InvocationTarget
	Receipt *Receipt `json:"receipt,omitzero"`
}

const MaximumPluginFailureCodeCharacters = frame.MaxNameBytes

type PluginCallFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type PluginChunk struct {
	Seq  string         `json:"seq"`
	Data jsontext.Value `json:"data"`
}
type PluginReply struct {
	Kind     string           `json:"kind"`
	Value    *PluginOutput    `json:"value,omitzero"`
	Failure  *FailureData     `json:"failure,omitzero"`
	Decision *CommandDecision `json:"decision,omitzero"`
}
type PluginStreamEvent struct {
	Chunk  *PluginChunk `json:"chunk,omitzero"`
	Result *PluginReply `json:"result,omitzero"`
}

type ListRolesRequest struct {
	PageQuery
	Role string `json:"role,omitempty"`
}

//flame:enum
type BindingAvailability string

const (
	BindingAvailable    BindingAvailability = "available"
	BindingUnselected   BindingAvailability = "unselected"
	BindingMissing      BindingAvailability = "missing"
	BindingDisabled     BindingAvailability = "disabled"
	BindingIncompatible BindingAvailability = "incompatible"
)

type BindingChoice struct {
	InstallationID string `json:"installationId"`
	ContributionID string `json:"contributionId"`
	ContractDigest string `json:"contractDigest"`
}

type Role struct {
	Role         string              `json:"role"`
	Version      string              `json:"version"`
	Choice       *BindingChoice      `json:"choice" wire:"nullable"`
	Resolved     *Source             `json:"resolved" wire:"nullable"`
	Availability BindingAvailability `json:"availability"`
	Candidates   []Source            `json:"candidates"`
}
type ChooseRoleRequest struct {
	Role     string  `json:"role"`
	Version  string  `json:"version"`
	Selected *Source `json:"selected" wire:"nullable"`
}
type ListCompositionsRequest struct {
	PageQuery
	Contract string `json:"contract,omitempty"`
}
type CompositionMember struct {
	Choice       BindingChoice       `json:"choice"`
	Resolved     *Source             `json:"resolved" wire:"nullable"`
	Availability BindingAvailability `json:"availability"`
}
type Composition struct {
	Contract   string              `json:"contract"`
	Version    string              `json:"version"`
	Members    []CompositionMember `json:"members"`
	Candidates []Source            `json:"candidates"`
}
type ComposeRequest struct {
	Contract string   `json:"contract"`
	Version  string   `json:"version"`
	Members  []Source `json:"members"`
}

//flame:enum
type PackageSourceKind string

const (
	PackageCatalog PackageSourceKind = "catalog"
	PackageUpload  PackageSourceKind = "upload"
)

type PackageSource struct {
	Kind      PackageSourceKind `json:"kind"`
	CatalogID string            `json:"catalogId,omitempty"`
	EntryID   string            `json:"entryId,omitempty"`
	Ref       string            `json:"ref,omitempty"`
	SHA256    string            `json:"sha256"`
}

// PluginLabel is what people read about a plugin or one of its settings. Title
// and Description are in English, the localized forms go by language tag.
type PluginLabel struct {
	Title                 string            `json:"title"`
	Description           string            `json:"description"`
	LocalizedTitles       map[string]string `json:"localizedTitles"`
	LocalizedDescriptions map[string]string `json:"localizedDescriptions"`
}

type CatalogEntry struct {
	PluginLabel
	CatalogID string `json:"catalogId"`
	EntryID   string `json:"entryId"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	SHA256    string `json:"sha256"`
	Trusted   bool   `json:"trusted"`
}
type ListPluginCatalogRequest struct {
	PageQuery
	CatalogID string `json:"catalogId,omitempty"`
	Search    string `json:"search,omitempty"`
}
type ListPluginsRequest struct {
	PageQuery
	InstallationID string `json:"installationId,omitempty"`
	Enabled        *bool  `json:"enabled,omitzero"`
}

//flame:enum
type PluginManagement string

const (
	PluginManual       PluginManagement = "manual"
	PluginDistribution PluginManagement = "distribution"
)

type PluginInstallation struct {
	Management          PluginManagement            `json:"management"`
	DistributionDigest  string                      `json:"distributionDigest,omitempty"`
	ID                  string                      `json:"id"`
	Version             string                      `json:"version"`
	Source              PackageSource               `json:"source"`
	Selected            ReleaseSummary              `json:"selected"`
	Staged              *ReleaseSummary             `json:"staged,omitzero"`
	FollowCatalogID     string                      `json:"followCatalogId,omitempty"`
	Enabled             bool                        `json:"enabled"`
	Presentation        PluginPresentation          `json:"presentation"`
	Realization         PluginRealization           `json:"realization"`
	UnavailableBackends []string                    `json:"unavailableBackends"`
	Inputs              map[string]PluginInputState `json:"inputs"`
	DisabledServers     []string                    `json:"disabledServers"`
	DisabledSkills      []string                    `json:"disabledSkills"`
}

//flame:enum
type PluginPresentation string

const (
	PluginPresentationAdmitted PluginPresentation = "admitted"
	PluginPresentationWithheld PluginPresentation = "withheld"
)

//flame:enum
type PluginRealization string

const (
	PluginRealizationAvailable   PluginRealization = "available"
	PluginRealizationUnavailable PluginRealization = "unavailable"
)

//flame:enum
type PluginInputStateType string

const (
	PluginInputUnset      PluginInputStateType = "unset"
	PluginInputConfigured PluginInputStateType = "configured"
	PluginInputValue      PluginInputStateType = "value"
)

type PluginInputState struct {
	State PluginInputStateType `json:"state"`
	Value *string              `json:"value,omitzero"`
}

type GetPluginContractRequest struct {
	Source Source `json:"source"`
}

type ContractDoc struct {
	Content    *Content    `json:"content,omitzero"`
	Source     Source      `json:"source"`
	Signatures []Signature `json:"signatures,omitzero"`
}

type Signature struct {
	Source    Source          `json:"source"`
	Operation PluginOperation `json:"operation"`
	Input     jsontext.Value  `json:"input"`
	Output    jsontext.Value  `json:"output"`
	Chunk     jsontext.Value  `json:"chunk,omitzero"`
}

type PluginOperation struct {
	PluginMethod
	Callable bool            `json:"callable"`
	Budget   OperationBudget `json:"budget"`
}

// A release describes a method. Only the contract read under the current
// authority can describe whether the caller may invoke it.
type PluginMethod struct {
	PositionField string   `json:"positionField,omitempty"`
	Name          string   `json:"name"`
	Kind          string   `json:"kind"`
	Target        string   `json:"target"`
	Delivery      string   `json:"delivery"`
	Audience      string   `json:"audience"`
	Resume        string   `json:"resume"`
	Errors        []string `json:"errors"`
}

type OperationBudget struct {
	Availability  string `json:"availability"`
	RequestBytes  int    `json:"requestBytes"`
	ResponseBytes int    `json:"responseBytes"`
	FrameBytes    int    `json:"frameBytes"`
	Reason        string `json:"reason,omitempty"`
}

type ReleaseID struct {
	InstallationID string `json:"installationId"`
	Release        string `json:"release"`
}

type ReleaseSummary struct {
	PluginLabel
	Digest         string `json:"digest"`
	Name           string `json:"name"`
	PackageVersion string `json:"packageVersion"`
	Isolated       bool   `json:"isolated"`
}

type Release struct {
	ReleaseID
	Summary ReleaseSummary `json:"summary"`
	ReleaseDeclarations
}

//flame:enum
type AssetPurpose string

const (
	AssetModule AssetPurpose = "module"
	AssetAsset  AssetPurpose = "asset"
	AssetLocale AssetPurpose = "locale"
)

type Asset struct {
	Path        string       `json:"path"`
	Purpose     AssetPurpose `json:"purpose"`
	ComponentID string       `json:"componentId,omitempty"`
	Bytes       string       `json:"bytes"`
	MediaType   string       `json:"mediaType"`
	SHA256      string       `json:"sha256"`
}

type ReleaseDeclarations struct {
	Assets        []Asset                   `json:"assets"`
	Contributions []PluginContribution      `json:"contributions"`
	Points        []PluginPoint             `json:"points"`
	Values        []PluginPointValue        `json:"values"`
	Components    []PluginClientComponent   `json:"components"`
	TerminalViews []PluginTerminalView      `json:"terminalViews"`
	Servers       []PluginServerDeclaration `json:"servers"`
	Inputs        []PluginInput             `json:"inputs"`
	Themes        []PluginTheme             `json:"themes"`
	Locales       []PluginLocale            `json:"locales"`
	Skills        []PluginSkill             `json:"skills"`
	Diagnostics   []PluginDiagnostic        `json:"diagnostics"`
}

type PluginRendererSelector struct {
	Kind     extension.RendererSelectorKind `json:"kind"`
	Name     string                         `json:"name,omitempty"`
	ServerID string                         `json:"serverId,omitempty"`
	Shape    extension.ResultShape          `json:"shape,omitzero"`
}

//flame:enum
type PluginBackendRuntime string

const (
	PluginBackendNative PluginBackendRuntime = "native"
	PluginBackendNode   PluginBackendRuntime = "node"
)

type PluginServerDeclaration struct {
	ID       string               `json:"id"`
	Runtime  PluginBackendRuntime `json:"runtime"`
	Entry    string               `json:"entry"`
	Args     []string             `json:"args"`
	OnDemand bool                 `json:"onDemand"`
}
type PluginInput struct {
	PluginLabel
	ID       string `json:"id"`
	Secret   bool   `json:"secret"`
	Required bool   `json:"required"`
	ServerID string `json:"serverId"`
	Key      string `json:"key"`
}

type PluginTheme struct {
	ID     string            `json:"id"`
	Title  string            `json:"title"`
	Scheme PluginThemeScheme `json:"scheme"`
	Colors PluginThemeColors `json:"colors"`
}

type PluginLocale struct {
	Tag   string `json:"tag"`
	Title string `json:"title"`
}

type ReadPluginLocaleRequest struct {
	ReleaseID
	Tag string `json:"tag"`
}

type PluginLocaleCatalog struct {
	Tag      string            `json:"tag"`
	Messages map[string]string `json:"messages"`
}

type PluginThemeColors struct {
	Background string `json:"background,omitempty"`
	Foreground string `json:"foreground,omitempty"`
	Accent     string `json:"accent,omitempty"`
	Muted      string `json:"muted,omitempty"`
	Border     string `json:"border,omitempty"`
}

//flame:enum
type PluginThemeScheme string

const (
	PluginThemeDark  PluginThemeScheme = "dark"
	PluginThemeLight PluginThemeScheme = "light"
)

type PluginSkill struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}
type PluginDiagnostic struct {
	Kind        PluginComponentType  `json:"kind"`
	ComponentID string               `json:"componentId,omitempty"`
	Code        PluginDiagnosticCode `json:"code"`
	Detail      string               `json:"detail,omitempty"`
}

//flame:enum
type PluginDiagnosticCode string

const (
	PluginDiagnosticUnknownField            PluginDiagnosticCode = "unknownField"
	PluginDiagnosticInvalidDeclaration      PluginDiagnosticCode = "invalidDeclaration"
	PluginDiagnosticUnsupportedContribution PluginDiagnosticCode = "unsupportedContribution"
	PluginDiagnosticComponentLimit          PluginDiagnosticCode = "componentLimit"
	PluginDiagnosticInvalidDependencies     PluginDiagnosticCode = "invalidDependencies"
	PluginDiagnosticUnavailableComponent    PluginDiagnosticCode = "unavailableComponent"
)

//flame:enum
type PluginComponentType string

const (
	PluginComponentManifestField  PluginComponentType = "manifestField"
	PluginComponentFlameExtension PluginComponentType = "flameExtension"
	PluginComponentExtensionField PluginComponentType = "extensionField"
	PluginComponentContribution   PluginComponentType = "contribution"
	PluginComponentSkills         PluginComponentType = "skills"
	PluginComponentSkill          PluginComponentType = "skill"
)

type InstallPluginRequest struct {
	Source   PackageSource `json:"source"`
	Isolated *bool         `json:"isolated,omitzero"`
}
type StagePluginRequest struct {
	InstallationID string        `json:"installationId"`
	Version        string        `json:"version"`
	Source         PackageSource `json:"source"`
}
type UninstallPluginRequest struct {
	InstallationID string `json:"installationId"`
	Version        string `json:"version"`
}
type SelectPluginRequest struct {
	ReleaseID
	Version string `json:"version"`
}
type SetPluginManagementRequest struct {
	ReleaseID
	Version    string           `json:"version"`
	Management PluginManagement `json:"management"`
}
type SetPluginReleaseTrackingRequest struct {
	ReleaseID
	Version   string  `json:"version"`
	CatalogID *string `json:"catalogId" wire:"nullable"`
}
type SetPluginEnablementRequest struct {
	ReleaseID
	Version string `json:"version"`
	Enabled bool   `json:"enabled"`
}
type ConfigurePluginRequest struct {
	ReleaseID
	Version string                `json:"version"`
	Inputs  map[string]SecretEdit `json:"inputs,omitzero"`
	Servers map[string]bool       `json:"servers,omitzero"`
	Skills  map[string]bool       `json:"skills,omitzero"`
}

type PluginContribution struct {
	ID           string              `json:"id"`
	ServerID     string              `json:"serverId"`
	Source       Source              `json:"source"`
	Composition  string              `json:"composition"`
	Scope        string              `json:"scope"`
	Roles        []string            `json:"roles"`
	Requirements []PluginRequirement `json:"requirements"`
	Background   bool                `json:"background"`
	AfterRun     bool                `json:"afterRun"`
	Operations   []PluginMethod      `json:"operations"`
}

type PluginRequirement struct {
	ID       string `json:"id"`
	Contract string `json:"contract"`
	Optional bool   `json:"optional"`
}

//flame:enum
type BindingKind string

const (
	BindingRequirements BindingKind = "requirements"
	BindingComposition  BindingKind = "composition"
)

type ResolveBindingsRequest struct {
	Kind     BindingKind `json:"kind"`
	Owner    *Source     `json:"owner,omitzero"`
	Contract *string     `json:"contract,omitzero"`
}

//flame:enum
type DependencyState string

const (
	DependencySatisfied     DependencyState = "satisfied"
	DependencyOptionalEmpty DependencyState = "optionalEmpty"
	DependencyMissing       DependencyState = "missing"
)

type Dependency struct {
	ID       string          `json:"id"`
	State    DependencyState `json:"state"`
	Bindings []Source        `json:"bindings"`
}

type Resolved struct {
	Version      string       `json:"version"`
	Ready        bool         `json:"ready"`
	Bindings     []Source     `json:"bindings"`
	Requirements []Dependency `json:"requirements"`
}

type PluginPoint struct {
	Scope       string         `json:"scope"`
	Composition string         `json:"composition"`
	Ordering    string         `json:"ordering"`
	Optional    bool           `json:"optional"`
	ID          string         `json:"id"`
	Contract    string         `json:"contract"`
	Attributes  jsontext.Value `json:"attributes"`
	Value       jsontext.Value `json:"value"`
}
type PluginPointValue struct {
	ID       string         `json:"id"`
	Contract string         `json:"contract"`
	Source   Source         `json:"source"`
	Value    jsontext.Value `json:"value"`
}

type ResolvePluginPointRequest struct {
	Owner      ReleaseID        `json:"owner"`
	PointID    string           `json:"pointId"`
	Target     framecall.Target `json:"target"`
	Attributes jsontext.Value   `json:"attributes"`
	// Nil inspects eligible sources. A non-nil list names the exact ordered
	// sources, including the empty choice for an optional selection.
	Order []Source `json:"order,omitzero"`
}
type PointResult struct {
	Version string             `json:"version"`
	Matches []PluginPointValue `json:"matches"`
}

type PluginClientComponent struct {
	ToolCategory builtin.ToolCategory `json:"toolCategory,omitzero"`
	TargetView   string               `json:"targetView,omitzero"`

	Selector        *PluginRendererSelector       `json:"selector,omitzero"`
	ID              string                        `json:"id"`
	Title           string                        `json:"title"`
	LocalizedTitles map[string]string             `json:"localizedTitles"`
	Scope           extension.ComponentScope      `json:"scope"`
	Placement       extension.ComponentPlacement  `json:"placement"`
	Entry           string                        `json:"entry"`
	Export          string                        `json:"export"`
	ContributionID  string                        `json:"contributionId,omitzero"`
	Material        string                        `json:"material,omitzero"`
	SettingsIntent  string                        `json:"settingsIntent,omitzero"`
	Resources       []extension.ComponentResource `json:"resources"`
	InlineResult    bool                          `json:"inlineResult"`
}

type PluginTerminalView struct {
	ID             string                       `json:"id"`
	Title          string                       `json:"title"`
	ContributionID string                       `json:"contributionId,omitempty"`
	HostAction     extension.TerminalHostAction `json:"hostAction,omitzero"`
	List           *PluginTerminalList          `json:"list,omitzero"`
	Actions        []PluginTerminalAction       `json:"actions"`
}

type PluginTerminalList struct {
	Method  string                 `json:"method"`
	Input   []PluginTerminalInput  `json:"input"`
	Rows    string                 `json:"rows"`
	Key     string                 `json:"key"`
	Refresh TopicName              `json:"refresh,omitempty"`
	Summary []PluginTerminalColumn `json:"summary"`
	Paging  *PluginTerminalPaging  `json:"paging,omitzero"`
	Columns []PluginTerminalColumn `json:"columns"`
}

type PluginTerminalPaging struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

type PluginTerminalColumn struct {
	Title string `json:"title"`
	Field string `json:"field"`
}

type PluginTerminalAction struct {
	ID      string                         `json:"id"`
	Title   string                         `json:"title"`
	Method  string                         `json:"method"`
	Target  extension.TerminalActionTarget `json:"target"`
	Confirm bool                           `json:"confirm"`
	Input   []PluginTerminalInput          `json:"input"`
}

type PluginTerminalInput struct {
	Path  string                `json:"path"`
	Value PluginTerminalBinding `json:"value"`
}

type PluginTerminalBinding struct {
	Source  extension.TerminalBindingSource `json:"source"`
	Value   jsontext.Value                  `json:"value,omitzero"`
	Field   string                          `json:"field,omitempty"`
	Context extension.TerminalContext       `json:"context,omitempty"`
	Form    *PluginTerminalFormField        `json:"form,omitzero"`
}

type PluginTerminalFormField struct {
	Title   string                     `json:"title"`
	Kind    extension.TerminalFormKind `json:"kind"`
	Options []string                   `json:"options,omitempty"`
	Default *PluginTerminalBinding     `json:"default,omitzero"`
}

type PluginAssetRequest struct {
	ReleaseID
	ComponentID string `json:"componentId"`
	Path        string `json:"path"`
}

type InvalidateContributionRequest struct {
	Source Source `json:"source"`
}
