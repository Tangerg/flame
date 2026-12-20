package plugin

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/identity"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	"github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

type TerminalView struct {
	ID           string
	Title        string
	Contribution ContributionID
	HostAction   extension.TerminalHostAction
	List         *TerminalList
	Actions      []TerminalAction
}

type TerminalList struct {
	Method  string
	Input   []InputBinding
	Rows    string
	Key     string
	Refresh string
	Summary []TerminalColumn
	Paging  *TerminalPaging
	Columns []TerminalColumn
}

type TerminalPaging struct {
	Input  string
	Output string
}

type TerminalColumn struct {
	Title string
	Field string
}

type TerminalAction struct {
	ID      string
	Title   string
	Method  string
	Target  extension.TerminalActionTarget
	Confirm bool
	Input   []InputBinding
}

type InputBinding struct {
	Path  string
	Value Binding
}

type Binding struct {
	Source  extension.TerminalBindingSource
	Literal framevalue.JSON
	Field   string
	Context extension.TerminalContext
	Form    *FormField
}

type FormField struct {
	Title   string
	Default *Binding
	Kind    extension.TerminalFormKind
	Options []string
}

func (v TerminalView) clone() TerminalView {
	if v.List != nil {
		list := *v.List
		list.Input = cloneBindings(list.Input)
		if list.Paging != nil {
			paging := *list.Paging
			list.Paging = &paging
		}
		list.Columns = slices.Clone(list.Columns)
		list.Summary = slices.Clone(list.Summary)
		v.List = &list
	}
	v.Actions = slices.Clone(v.Actions)
	for i := range v.Actions {
		v.Actions[i].Input = cloneBindings(v.Actions[i].Input)
	}
	return v
}

func cloneBindings(bindings []InputBinding) []InputBinding {
	bindings = slices.Clone(bindings)
	for i := range bindings {
		bindings[i].Value = bindings[i].Value.clone()
	}
	return bindings
}

func (b Binding) clone() Binding {
	if b.Form != nil {
		form := *b.Form
		form.Options = slices.Clone(form.Options)
		if form.Default != nil {
			value := form.Default.clone()
			form.Default = &value
		}
		b.Form = &form
	}
	return b
}

func (b *Builder) AdmitTerminalView(value TerminalView) error {
	value = value.clone()
	if !identity.ValidDeclarationID(value.ID) {
		return refuse(DiagnosticInvalidDeclaration, "invalid terminal view identity %q", value.ID)
	}
	if !validTerminalTitle(value.Title) {
		return refuse(DiagnosticInvalidDeclaration, "invalid terminal view %q title", value.ID)
	}
	if slices.ContainsFunc(b.declaration.TerminalViews, func(current TerminalView) bool { return current.ID == value.ID }) {
		return refuse(DiagnosticInvalidDeclaration, "duplicate terminal view %q", value.ID)
	}
	if (value.List == nil) == (value.HostAction == "") {
		return refuse(DiagnosticInvalidDeclaration, "terminal view %q requires exactly one of list or hostAction", value.ID)
	}
	if value.HostAction != "" {
		if err := b.admitTerminalHostAction(value); err != nil {
			return err
		}
		b.declaration.TerminalViews = append(b.declaration.TerminalViews, value)
		return nil
	}
	if value.Contribution == "" {
		if err := admitRuntimeTerminalList(value); err != nil {
			return refuse(DiagnosticInvalidDeclaration, "terminal view %q list: %v", value.ID, err)
		}
		b.declaration.TerminalViews = append(b.declaration.TerminalViews, value)
		return nil
	}
	contribution, found := b.release().Contribution(value.Contribution)
	if !found {
		return refuse(DiagnosticInvalidDependencies, "terminal view %q has no declared callable contribution", value.ID)
	}
	contract, err := plugincontract.ParseCapability(contribution.Contract.Bytes())
	if err != nil {
		return refuse(DiagnosticInvalidDependencies, "terminal view %q contract: %v", value.ID, err)
	}
	if err := admitTerminalList(contract, *value.List); err != nil {
		return refuse(DiagnosticInvalidDeclaration, "terminal view %q list: %v", value.ID, err)
	}
	rows, err := listRowSchema(contract, *value.List)
	if err != nil {
		return refuse(DiagnosticInvalidDeclaration, "terminal view %q list: %v", value.ID, err)
	}
	actions := make(map[string]bool, len(value.Actions))
	for _, action := range value.Actions {
		if actions[action.ID] {
			return refuse(DiagnosticInvalidDeclaration, "terminal view %q repeats action %q", value.ID, action.ID)
		}
		actions[action.ID] = true
		if err := admitTerminalAction(contract, rows, action); err != nil {
			return refuse(DiagnosticInvalidDeclaration, "terminal view %q action %q: %v", value.ID, action.ID, err)
		}
	}
	b.declaration.TerminalViews = append(b.declaration.TerminalViews, value)
	return nil
}

func (b *Builder) admitTerminalHostAction(view TerminalView) error {
	if len(view.Actions) != 0 {
		return refuse(DiagnosticInvalidDeclaration, "terminal host action %q cannot declare list actions", view.ID)
	}
	switch view.HostAction {
	case extension.TerminalImportSession, extension.TerminalExportSession:
		if view.Contribution != "" {
			return refuse(DiagnosticInvalidDeclaration, "terminal host action %q cannot declare a contribution", view.ID)
		}
	case extension.TerminalRecordFeedback:
		expected, err := pluginsdk.FeedbackContract()
		if err != nil {
			return err
		}
		contribution, found := b.release().Contribution(view.Contribution)
		if !found || contribution.Contract != expected.Identity() {
			return refuse(DiagnosticInvalidDependencies, "terminal host action %q requires its own feedback contribution", view.ID)
		}
	default:
		return refuse(DiagnosticInvalidDeclaration, "terminal view %q has unknown host action %q", view.ID, view.HostAction)
	}
	return nil
}

func admitRuntimeTerminalList(view TerminalView) error {
	list := view.List
	if list.Method == "" || list.Refresh == "" || !validTerminalPath(list.Rows) || !validTerminalPath(list.Key) {
		return fmt.Errorf("Runtime list requires a query, refresh topic, rows and row key")
	}
	if len(view.Actions) != 0 {
		return fmt.Errorf("Runtime list supports a single read-only projection")
	}
	if len(list.Columns) == 0 {
		return fmt.Errorf("a list names at least one column")
	}
	invalidColumn := func(column TerminalColumn) bool {
		return !validTerminalTitle(column.Title) || !validTerminalPath(column.Field)
	}
	if slices.ContainsFunc(list.Columns, invalidColumn) || slices.ContainsFunc(list.Summary, invalidColumn) {
		return fmt.Errorf("invalid list field")
	}
	var paths []string
	if list.Paging != nil {
		if !validTerminalPath(list.Paging.Input) || !validTerminalPath(list.Paging.Output) {
			return fmt.Errorf("invalid Runtime list paging paths")
		}
		paths = append(paths, list.Paging.Input)
	}
	for _, binding := range list.Input {
		if !validTerminalPath(binding.Path) || terminalPathOverlaps(paths, binding.Path) {
			return fmt.Errorf("invalid or overlapping input %q", binding.Path)
		}
		switch binding.Value.Source {
		case extension.TerminalBindingValue:
		case extension.TerminalBindingContext:
			if !binding.Value.Context.Valid() {
				return fmt.Errorf("unknown context %q", binding.Value.Context)
			}
		default:
			return fmt.Errorf("Runtime list input %q requires a literal or captured context", binding.Path)
		}
		paths = append(paths, binding.Path)
	}
	return nil
}

func validTerminalPath(path string) bool {
	return path != "" && !slices.Contains(splitPath(path), "")
}

func validTerminalTitle(title string) bool {
	return title != "" && len(title) <= MaxPresentationTitleBytes && utf8.ValidString(title)
}

func admitTerminalList(contract *plugincontract.Capability, list TerminalList) error {
	method, err := terminalMethod(contract, list.Method)
	if err != nil {
		return err
	}
	if method.Kind() != frame.Query {
		return fmt.Errorf("method %q is not a query", list.Method)
	}
	input, err := newSchemaNode(method.Descriptor().Input)
	if err != nil {
		return err
	}
	bound := make([]string, 0, len(list.Input)+1)
	if list.Paging != nil {
		output, err := newSchemaNode(method.Descriptor().Output)
		if err != nil {
			return err
		}
		if cursor, ok := input.property(list.Paging.Input); !ok || !slices.Equal(cursor.inputTypes(), []framevalue.SchemaType{framevalue.SchemaTypeString}) {
			return fmt.Errorf("paging input %q must be a string input property", list.Paging.Input)
		}
		if cursor, ok := output.property(list.Paging.Output); !ok || !cursor.isType(framevalue.SchemaTypeString) {
			return fmt.Errorf("paging output %q must be a string output property", list.Paging.Output)
		}
		bound = append(bound, list.Paging.Input)
	}
	for _, binding := range list.Input {
		if binding.Value.Source == extension.TerminalBindingRow {
			return fmt.Errorf("input %q reads a row before the list has one", binding.Path)
		}
	}
	return admitBindings(input, list.Input, nil, bound)
}

func listRowSchema(contract *plugincontract.Capability, list TerminalList) (schemaNode, error) {
	method, _ := contract.Method(list.Method)
	output, err := newSchemaNode(method.Descriptor().Output)
	if err != nil {
		return schemaNode{}, err
	}
	if !output.isType(framevalue.SchemaTypeObject) {
		return schemaNode{}, fmt.Errorf("list output must be an object")
	}
	for _, column := range list.Summary {
		if !validTerminalTitle(column.Title) {
			return schemaNode{}, fmt.Errorf("summary field %q has an invalid title", column.Field)
		}
		if _, ok := output.property(column.Field); !ok {
			return schemaNode{}, fmt.Errorf("summary field %q is not an output property", column.Field)
		}
	}
	rows, ok := output.property(list.Rows)
	if !ok {
		return schemaNode{}, fmt.Errorf("rows %q is not an output property", list.Rows)
	}
	row, ok := rows.items()
	if !ok {
		return schemaNode{}, fmt.Errorf("rows %q is not an array", list.Rows)
	}
	if !row.isType(framevalue.SchemaTypeObject) {
		return schemaNode{}, fmt.Errorf("rows %q must contain objects", list.Rows)
	}
	if _, ok := row.property(list.Key); !ok {
		return schemaNode{}, fmt.Errorf("key %q is not a row property", list.Key)
	}
	if len(list.Columns) == 0 {
		return schemaNode{}, fmt.Errorf("a list names at least one column")
	}
	for _, column := range list.Columns {
		if !validTerminalTitle(column.Title) {
			return schemaNode{}, fmt.Errorf("column %q has an invalid title", column.Field)
		}
		if _, ok := row.property(column.Field); !ok {
			return schemaNode{}, fmt.Errorf("column %q is not a row property", column.Field)
		}
	}
	return row, nil
}

func admitTerminalAction(contract *plugincontract.Capability, row schemaNode, action TerminalAction) error {
	if !identity.ValidDeclarationID(action.ID) {
		return fmt.Errorf("invalid action identity")
	}
	if !validTerminalTitle(action.Title) {
		return fmt.Errorf("invalid action title")
	}
	if !action.Target.Valid() {
		return fmt.Errorf("unknown target %q", action.Target)
	}
	method, err := terminalMethod(contract, action.Method)
	if err != nil {
		return err
	}
	input, err := newSchemaNode(method.Descriptor().Input)
	if err != nil {
		return err
	}
	var rows *schemaNode
	if action.Target == extension.TerminalActionRow {
		rows = &row
	}
	return admitBindings(input, action.Input, rows, nil)
}

func terminalMethod(contract *plugincontract.Capability, name string) (frame.Method, error) {
	method, found := contract.Method(name)
	if !found {
		return frame.Method{}, fmt.Errorf("method %q is not in the contribution contract", name)
	}
	if method.Target() != extension.ScopeInstallation || method.Streaming() {
		return frame.Method{}, fmt.Errorf("terminal method %q requires unary delivery and an installation target", name)
	}
	return method, nil
}

func admitBindings(input schemaNode, bindings []InputBinding, row *schemaNode, alsoBound []string) error {
	if !input.acceptsType(framevalue.SchemaTypeObject) {
		return fmt.Errorf("terminal input must accept an object")
	}
	paths := slices.Clone(alsoBound)
	for _, binding := range bindings {
		if terminalPathOverlaps(paths, binding.Path) {
			return fmt.Errorf("input %q overlaps another binding", binding.Path)
		}
		property, ok := input.property(binding.Path)
		if !ok {
			return fmt.Errorf("input %q is not an input property", binding.Path)
		}
		if err := admitBinding(binding.Value, property, row, inputBinding); err != nil {
			return fmt.Errorf("input %q: %w", binding.Path, err)
		}
		paths = append(paths, binding.Path)
	}
	return input.requireBound("", paths)
}

func terminalPathOverlaps(paths []string, candidate string) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		return path == candidate || strings.HasPrefix(path, candidate+"/") || strings.HasPrefix(candidate, path+"/")
	})
}

// A form field's default is filled before the form opens, so it cannot itself be a form field.
type bindingPosition int

const (
	inputBinding bindingPosition = iota
	formDefaultBinding
)

func admitBinding(value Binding, property schemaNode, row *schemaNode, position bindingPosition) error {
	switch value.Source {
	case extension.TerminalBindingValue:
		if err := property.validate(value.Literal.Bytes()); err != nil {
			return fmt.Errorf("value binding: %w", err)
		}
	case extension.TerminalBindingRow:
		if row == nil {
			return fmt.Errorf("reads a row the target does not select")
		}
		if _, ok := row.property(value.Field); !ok {
			return fmt.Errorf("row field %q is not a row property", value.Field)
		}
	case extension.TerminalBindingContext:
		if !value.Context.Valid() {
			return fmt.Errorf("unknown context %q", value.Context)
		}
	case extension.TerminalBindingForm:
		if position == formDefaultBinding || value.Form == nil {
			return fmt.Errorf("a form field cannot appear here")
		}
		if !validTerminalTitle(value.Form.Title) {
			return fmt.Errorf("form field has an invalid title")
		}
		kind, options, ok := property.formKind()
		if !ok {
			return fmt.Errorf("a form field must be a string, number, integer, boolean or string enum")
		}
		value.Form.Kind, value.Form.Options = kind, options
		if value.Form.Default != nil {
			if err := admitBinding(*value.Form.Default, property, row, formDefaultBinding); err != nil {
				return fmt.Errorf("default: %w", err)
			}
		}
	default:
		return fmt.Errorf("unknown binding source %q", value.Source)
	}
	return nil
}

func (r Release) TerminalViews() []TerminalView {
	views := slices.Clone(r.declaration.TerminalViews)
	for i := range views {
		views[i] = views[i].clone()
	}
	return views
}

func splitPath(path string) []string {
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}
