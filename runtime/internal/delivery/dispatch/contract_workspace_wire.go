package dispatch

import (
	"github.com/Tangerg/flame/runtime/internal/delivery"
	"github.com/Tangerg/flame/sdk/go/protocol"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

func registerDiffUnions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.DiffRow](), Variants: []VariantSpec{
		{Tag: string(protocol.DiffRowHunk), Required: []string{"text", "noNewline"}},
		{Tag: string(protocol.DiffRowContext), Required: []string{"text", "noNewline", "leftLine", "rightLine"}},
		{Tag: string(protocol.DiffRowAdded), Required: []string{"text", "noNewline", "rightLine"}},
		{Tag: string(protocol.DiffRowDeleted), Required: []string{"text", "noNewline", "leftLine"}},
	}})
}

func registerWorkspaceConditions(s *Shapes) {
	s.union(UnionSpec{Discriminator: "kind", GoType: typeOf[protocol.Locator](), Variants: []VariantSpec{
		{Tag: string(protocol.LocatorDefault)},
		{Tag: string(protocol.LocatorHostPath), Required: []string{"path"}},
		{Tag: string(protocol.LocatorRoot), Required: []string{"rootId"}, Optional: []string{"path"}},
		{Tag: string(protocol.LocatorRepository), Required: []string{"rootId"}},
	}})

	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.ReadFileRequest](), Rules: []ConditionalRule{
		{When: whenEquals("mode", string(protocol.ReadRaw)), Forbidden: []string{"firstLine", "focus", "lineCount", "byteLimit", "fromEnd"}},
		{When: []delivery.FieldCondition{{Field: "fromEnd", Operator: delivery.OperatorTrue}}, Forbidden: []string{"firstLine", "focus"}},
		{When: whenPresent("focus"), Forbidden: []string{"firstLine", "lineCount"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.FileRead](), Rules: []ConditionalRule{
		{RequiredAny: []string{"text", "file"}},
		{When: whenPresent("text"), Forbidden: []string{"file"}},
		{When: whenPresent("file"), Forbidden: []string{"text", "firstLine", "lastLine"}},
		{When: whenPresent("firstLine"), Required: []string{"lastLine", "text"}},
		{When: whenPresent("lastLine"), Required: []string{"firstLine", "text"}},
	}})
	s.constraint(ObjectConstraintSpec{GoType: typeOf[protocol.FileChange](), Rules: []ConditionalRule{
		{When: whenEquals("kind", string(protocol.ChangeRenamed)), Required: []string{"oldPath"}},
		{When: []delivery.FieldCondition{{Field: "binary", Operator: delivery.OperatorTrue}}, Forbidden: []string{"addedLines", "deletedLines"}},
	}})
}

func wideField(name string) FieldConstraint {
	return FieldConstraint{Field: name, Kind: ConstraintPattern, Value: `^(0|[1-9][0-9]*)$`}
}

func registerWorkspaceValues(s *Shapes) {
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListWorkspacesRequest](), Constraints: resourceIDs("projectId", "workspaceId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ListTasksRequest](), Constraints: resourceIDs("sourceId", "workspaceId", "taskId")})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Range](), Constraints: []FieldConstraint{wideField("start"), wideField("end")}})

	nonEmpty[protocol.ListFilesRequest](s, "workspaceId")
	nonEmpty[protocol.Files](s, "revision")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.FileEntry](), Constraints: []FieldConstraint{{Field: "path", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}, wideField("bytes")}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.Search](), Constraints: []FieldConstraint{{Field: "revision", Kind: ConstraintNonEmpty}, wideField("sourceBytes")}})
	nonEmpty[protocol.Match](s, "path", "version")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.FileRead](), Constraints: []FieldConstraint{
		{Field: "path", Kind: ConstraintNonEmpty}, {Field: "version", Kind: ConstraintNonEmpty}, {Field: "mediaType", Kind: ConstraintNonEmpty},
		wideField("bytes"), {Field: "sha256", Kind: ConstraintPattern, Value: framevalue.DigestPattern()},
		{Field: "firstLine", Kind: ConstraintPositive}, {Field: "lastLine", Kind: ConstraintPositive},
	}})
	nonEmpty[protocol.TaskTree](s, "id", "sourceId", "version", "baseCommit")
	nonEmpty[protocol.TaskKey](s, "taskId", "version")
	nonEmpty[protocol.CreateTaskRequest](s, "sourceId", "revision", "base")
	nonEmpty[protocol.HandoffRequest](s, "digest")
	nonEmpty[protocol.WorkspaceRequest](s, "workspaceId")
	nonEmpty[protocol.Locator](s, "rootId")
	nonEmpty[protocol.ListChangesRequest](s, "workspaceId")
	nonEmpty[protocol.GetDiffRequest](s, "workspaceId")
	nonEmpty[protocol.Comparison](s, "workspaceId", "repositoryId", "revision", "indexDigest")
	nonEmpty[protocol.FileChange](s, "id", "path")
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.DiffRow](), Constraints: []FieldConstraint{
		{Field: "leftLine", Kind: ConstraintPositive}, {Field: "rightLine", Kind: ConstraintPositive},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.FileFocus](), Constraints: []FieldConstraint{
		{Field: "line", Kind: ConstraintPositive}, {Field: "before", Kind: ConstraintNonNegative},
	}})
	s.valueConstraint(FieldConstraintSpec{GoType: typeOf[protocol.ReadFileRequest](), Constraints: []FieldConstraint{
		{Field: "workspaceId", Kind: ConstraintNonEmpty}, {Field: "path", Kind: ConstraintNonEmpty}, {Field: "firstLine", Kind: ConstraintPositive}, {Field: "lineCount", Kind: ConstraintPositive}, {Field: "byteLimit", Kind: ConstraintPositive},
	}})
	nonEmpty[protocol.SearchFilesRequest](s, "workspaceId", "query")
}
