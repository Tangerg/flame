package wire

import (
	"github.com/Tangerg/flame/plugins/knowledgebase/internal/knowledge"
	"github.com/Tangerg/flame/sdk/go/plugin/researchartifact"
)

const (
	AcceptWork    = "flame.knowledgebase/accept-work.v1"
	ReadWork      = "flame.knowledgebase/read-work.v1"
	ReviewProject = "flame.knowledgebase/review-project.v1"
)

type ClaimRef struct {
	ID       string `json:"id" jsonschema:"minLength=1,maxLength=128"`
	Revision int64  `json:"revision" jsonschema:"minimum=1"`
}

type ArtifactRef struct {
	InstallationID string `json:"installationId"`
	ID             string `json:"id" jsonschema:"pattern=^[a-f0-9]{64}$"`
	Revision       string `json:"revision" jsonschema:"pattern=^[a-f0-9]{64}$"`
}

type ResearchMethod struct {
	Name         string `json:"name" jsonschema:"minLength=1,maxLength=128"`
	Instructions string `json:"instructions" jsonschema:"minLength=1,maxLength=8192"`
}

type WorkAccept struct {
	Project          string         `json:"project"`
	ID               string         `json:"id" jsonschema:"minLength=1,maxLength=128"`
	ExpectedRevision int64          `json:"expectedRevision" jsonschema:"minimum=0"`
	Title            string         `json:"title" jsonschema:"minLength=1,maxLength=128"`
	Method           ResearchMethod `json:"method"`
	Claims           []ClaimRef     `json:"claims" jsonschema:"minItems=1,maxItems=16"`
	Artifact         ArtifactRef    `json:"artifact"`
}

type WorkSelection struct {
	ID       string `json:"id" jsonschema:"minLength=1,maxLength=128"`
	Revision int64  `json:"revision,omitempty" jsonschema:"minimum=0"`
}

type WorkRead struct {
	Project string `json:"project"`
	WorkSelection
}

type ToolWorkInput struct {
	ID       string `json:"id" jsonschema:"minLength=1,maxLength=128" jsonschema_description:"Research work id the user gave."`
	Revision int64  `json:"revision,omitempty" jsonschema:"minimum=0" jsonschema_description:"Work revision. Defaults to the latest."`
}

type WorkReceipt struct {
	ID            string `json:"id"`
	Revision      int64  `json:"revision"`
	MethodVersion string `json:"methodVersion"`
}

type WorkChange string

const (
	ClaimsChanged       WorkChange = "claims"
	DocumentChanged     WorkChange = "document"
	DocumentUnavailable WorkChange = "gone"
	WorkWithheld        WorkChange = "withheld"
)

func (WorkChange) JSONSchemaEnum() []string {
	return []string{string(ClaimsChanged), string(DocumentChanged), string(DocumentUnavailable), string(WorkWithheld)}
}

type WorkSummary struct {
	WorkReceipt
	Title   string       `json:"title"`
	Changes []WorkChange `json:"changes"`
}

type ListedWork struct {
	WorkSummary
	MethodName    string `json:"methodName,omitempty"`
	DocumentTitle string `json:"documentTitle,omitempty"`
}

type ProjectReview struct {
	Materials []knowledge.Summary `json:"materials"`
	Claims    []ClaimSummary      `json:"claims"`
	Works     []ListedWork        `json:"works"`
	Unread    int                 `json:"unread" jsonschema:"minimum=0" jsonschema_description:"Number of Works omitted because their deliverable provider failed."`
}

type WorkView struct {
	WorkSummary
	State    string                     `json:"state"`
	Method   *ResearchMethod            `json:"method,omitzero"`
	Claims   []ClaimRead                `json:"claims"`
	Artifact *ArtifactRef               `json:"artifact,omitzero"`
	Evidence *researchartifact.Evidence `json:"evidence,omitzero"`
}
