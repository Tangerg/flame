package plugin

import (
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/Tangerg/flame/sdk/go/extension"
	pluginsdk "github.com/Tangerg/flame/sdk/go/plugin"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"
	frame "github.com/Tangerg/frame/sdk/go"
	framevalue "github.com/Tangerg/frame/sdk/go/value"
)

// TerminalView is a page of the terminal client. It shows either a list, of the
// plugin's own contribution or of a Runtime query, or one host action.
type TerminalView struct {
	ID           string                       `json:"id"`
	Title        string                       `json:"title"`
	Contribution ContributionID               `json:"contribution,omitzero"`
	HostAction   extension.TerminalHostAction `json:"hostAction,omitzero"`
	List         *TerminalList                `json:"list,omitzero"`
	Actions      []TerminalAction             `json:"actions,omitzero"`
}

type TerminalList struct {
	Method  string             `json:"method"`
	Input   map[string]Binding `json:"input,omitzero"`
	Rows    string             `json:"rows"`
	Key     string             `json:"key"`
	Refresh string             `json:"refresh,omitzero"`
	Summary []TerminalColumn   `json:"summary,omitzero"`
	Paging  *TerminalPaging    `json:"paging,omitzero"`
	Columns []TerminalColumn   `json:"columns"`
}

type TerminalPaging struct {
	Input  string `json:"input"`
	Output string `json:"output"`
}

type TerminalColumn struct {
	Title string `json:"title"`
	Field string `json:"field"`
}

type TerminalAction struct {
	ID      string                         `json:"id"`
	Title   string                         `json:"title"`
	Method  string                         `json:"method"`
	Target  extension.TerminalActionTarget `json:"target"`
	Confirm bool                           `json:"confirm,omitzero"`
	Input   map[string]Binding             `json:"input,omitzero"`
}

// Binding says where one input of a method comes from: from a person who fills
// in a form, or from what is known without asking.
type Binding struct {
	Fill
	Form *FormField `json:"form,omitzero"`
}

// Fill is a literal, a member of the row that a person chose, or a fact about
// where the view is open.
type Fill struct {
	Value   framevalue.JSON           `json:"value,omitzero"`
	Row     string                    `json:"row,omitzero"`
	Context extension.TerminalContext `json:"context,omitzero"`
}

// FormField asks a person. What the field takes follows from the contract.
type FormField struct {
	Title     string                     `json:"title"`
	Default   *Fill                      `json:"default,omitzero"`
	Workspace bool                       `json:"workspace,omitzero"`
	Kind      extension.TerminalFormKind `json:"-"`
	Options   []string                   `json:"-"`
}

func (v TerminalView) clone() TerminalView {
	if v.List != nil {
		list := *v.List
		list.Input = cloneBindings(list.Input)
		list.Columns = slices.Clone(list.Columns)
		list.Summary = slices.Clone(list.Summary)
		if list.Paging != nil {
			list.Paging = new(*list.Paging)
		}
		v.List = &list
	}
	v.Actions = cloneEach(v.Actions, func(action TerminalAction) TerminalAction {
		action.Input = cloneBindings(action.Input)
		return action
	})
	return v
}

func cloneBindings(bindings map[string]Binding) map[string]Binding {
	bindings = maps.Clone(bindings)
	for path, binding := range bindings {
		if binding.Form == nil {
			continue
		}
		form := *binding.Form
		form.Options = slices.Clone(form.Options)
		if form.Default != nil {
			form.Default = new(*form.Default)
		}
		binding.Form = &form
		bindings[path] = binding
	}
	return bindings
}

// Source is where an admitted input comes from.
func (b Binding) Source() extension.TerminalBindingSource {
	if b.Form != nil {
		return extension.TerminalBindingForm
	}
	return b.Fill.Source()
}

func (f Fill) Source() extension.TerminalBindingSource {
	switch {
	case f.Value != framevalue.JSON{}:
		return extension.TerminalBindingValue
	case f.Row != "":
		return extension.TerminalBindingRow
	default:
		return extension.TerminalBindingContext
	}
}

func (v TerminalView) name() string { return v.ID }

func (d *Declaration) admitTerminalView(v *TerminalView) error {
	if err := validateDeclarationID(v.ID); err != nil {
		return err
	}
	if err := validateTitle(v.Title); err != nil {
		return err
	}
	if (v.List == nil) == (v.HostAction == "") {
		return errors.New("a view has either a list or a hostAction")
	}
	if v.HostAction != "" {
		return d.admitHostAction(v)
	}
	if v.Contribution == "" {
		return v.validateRuntimeList()
	}
	contribution, declared := d.contribution(v.Contribution)
	if !declared {
		return fmt.Errorf("the plugin has no contribution %q", v.Contribution)
	}
	if err := v.List.admitQuery(contribution.Contract); err != nil {
		return fmt.Errorf("list: %w", err)
	}
	row, err := v.List.rowSchema(contribution.Contract)
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}
	return admitEach("action", v.Actions, TerminalAction.name, func(action *TerminalAction) error {
		return action.admit(contribution.Contract, row)
	})
}

func (d *Declaration) admitHostAction(v *TerminalView) error {
	if len(v.Actions) != 0 {
		return errors.New("a hostAction has no actions of a list")
	}
	switch v.HostAction {
	case extension.TerminalImportSession, extension.TerminalExportSession, extension.TerminalShowContext, extension.TerminalCompactSession:
		if v.Contribution != "" {
			return fmt.Errorf("the hostAction %s takes no contribution", v.HostAction)
		}
	case extension.TerminalRecordFeedback:
		expected, err := pluginsdk.FeedbackContract()
		if err != nil {
			return err
		}
		contribution, declared := d.contribution(v.Contribution)
		if !declared || contribution.Contract.Identity() != expected.Identity() {
			return fmt.Errorf("the hostAction %s needs a contribution of the contract %s", v.HostAction, expected.Config().Reference)
		}
	default:
		return fmt.Errorf("unknown hostAction %q", v.HostAction)
	}
	return nil
}

// A list of a Runtime query reads the answer by paths alone, because the plugin
// declares no contract for it.
func (v TerminalView) validateRuntimeList() error {
	list := v.List
	if list.Method == "" || list.Refresh == "" {
		return errors.New("a list of a Runtime query names its method and what refreshes it")
	}
	if len(v.Actions) != 0 {
		return errors.New("a list of a Runtime query has no actions")
	}
	paths := []string{list.Rows, list.Key}
	for _, column := range slices.Concat(list.Columns, list.Summary) {
		paths = append(paths, column.Field)
	}
	if list.Paging != nil {
		paths = append(paths, list.Paging.Input, list.Paging.Output)
	}
	for _, path := range paths {
		if !validTerminalPath(path) {
			return fmt.Errorf("%q is no JSON pointer to a member", path)
		}
	}
	if err := list.validateColumns(); err != nil {
		return err
	}
	bound := list.pagingInput()
	for _, path := range slices.Sorted(maps.Keys(list.Input)) {
		if !validTerminalPath(path) || terminalPathOverlaps(bound, path) {
			return fmt.Errorf("the input %q is no JSON pointer to a member of its own", path)
		}
		binding := list.Input[path]
		if err := binding.validateSource(); err != nil {
			return fmt.Errorf("input %q: %w", path, err)
		}
		if source := binding.Source(); source != extension.TerminalBindingValue && source != extension.TerminalBindingContext {
			return fmt.Errorf("input %q: a list of a Runtime query takes a value or a context", path)
		}
		bound = append(bound, path)
	}
	return nil
}

func (l TerminalList) pagingInput() []string {
	if l.Paging == nil {
		return nil
	}
	return []string{l.Paging.Input}
}

func (l TerminalList) validateColumns() error {
	if len(l.Columns) == 0 {
		return errors.New("a list has at least one column")
	}
	for _, column := range slices.Concat(l.Columns, l.Summary) {
		if err := validateTitle(column.Title); err != nil {
			return fmt.Errorf("column %q: %w", column.Field, err)
		}
	}
	return nil
}

func validTerminalPath(path string) bool {
	return path != "" && jsontext.Pointer(path).IsValid()
}

func (l TerminalList) admitQuery(contract *plugincontract.Capability) error {
	method, err := terminalMethod(contract, l.Method)
	if err != nil {
		return err
	}
	if method.Kind() != frame.Query {
		return fmt.Errorf("the method %q is not a query", l.Method)
	}
	input, err := newSchemaNode(method.Descriptor().Input)
	if err != nil {
		return err
	}
	if l.Paging != nil {
		output, err := newSchemaNode(method.Descriptor().Output)
		if err != nil {
			return err
		}
		if cursor, ok := input.property(l.Paging.Input); !ok || !slices.Equal(cursor.inputTypes(), []framevalue.SchemaType{framevalue.SchemaTypeString}) {
			return fmt.Errorf("the paging input %q is no string member of the input", l.Paging.Input)
		}
		if cursor, ok := output.property(l.Paging.Output); !ok || !cursor.isType(framevalue.SchemaTypeString) {
			return fmt.Errorf("the paging output %q is no string member of the output", l.Paging.Output)
		}
	}
	return admitBindings(input, l.Input, nil, l.pagingInput())
}

func (l TerminalList) rowSchema(contract *plugincontract.Capability) (schemaNode, error) {
	method, _ := contract.Method(l.Method)
	output, err := newSchemaNode(method.Descriptor().Output)
	if err != nil {
		return schemaNode{}, err
	}
	if err := l.validateColumns(); err != nil {
		return schemaNode{}, err
	}
	if !output.isType(framevalue.SchemaTypeObject) {
		return schemaNode{}, errors.New("the output is no object")
	}
	for _, column := range l.Summary {
		if _, ok := output.property(column.Field); !ok {
			return schemaNode{}, fmt.Errorf("the summary field %q is no member of the output", column.Field)
		}
	}
	rows, ok := output.property(l.Rows)
	if !ok {
		return schemaNode{}, fmt.Errorf("the rows %q are no member of the output", l.Rows)
	}
	row, ok := rows.items()
	if !ok || !row.isType(framevalue.SchemaTypeObject) {
		return schemaNode{}, fmt.Errorf("the rows %q are no array of objects", l.Rows)
	}
	if _, ok := row.property(l.Key); !ok {
		return schemaNode{}, fmt.Errorf("the key %q is no member of a row", l.Key)
	}
	for _, column := range l.Columns {
		if _, ok := row.property(column.Field); !ok {
			return schemaNode{}, fmt.Errorf("the column %q is no member of a row", column.Field)
		}
	}
	return row, nil
}

func (a TerminalAction) name() string { return a.ID }

func (a *TerminalAction) admit(contract *plugincontract.Capability, row schemaNode) error {
	if err := validateDeclarationID(a.ID); err != nil {
		return err
	}
	if err := validateTitle(a.Title); err != nil {
		return err
	}
	if !a.Target.Valid() {
		return fmt.Errorf("unknown target %q", a.Target)
	}
	method, err := terminalMethod(contract, a.Method)
	if err != nil {
		return err
	}
	input, err := newSchemaNode(method.Descriptor().Input)
	if err != nil {
		return err
	}
	if a.Target == extension.TerminalActionRow {
		return admitBindings(input, a.Input, &row, nil)
	}
	return admitBindings(input, a.Input, nil, nil)
}

func terminalMethod(contract *plugincontract.Capability, name string) (frame.Method, error) {
	method, found := contract.Method(name)
	if !found {
		return frame.Method{}, fmt.Errorf("the contract has no method %q", name)
	}
	if method.Target() != extension.ScopeInstallation || method.Streaming() {
		return frame.Method{}, fmt.Errorf("the method %q streams or has another target than the installation", name)
	}
	return method, nil
}

// admitBindings checks every input against the schema of the method. A target
// without a row has none to read.
func admitBindings(input schemaNode, bindings map[string]Binding, row *schemaNode, bound []string) error {
	if !input.acceptsType(framevalue.SchemaTypeObject) {
		return errors.New("the method takes no object")
	}
	bound = slices.Clone(bound)
	for _, path := range slices.Sorted(maps.Keys(bindings)) {
		if terminalPathOverlaps(bound, path) {
			return fmt.Errorf("the input %q overlaps another one", path)
		}
		property, ok := input.property(path)
		if !ok {
			return fmt.Errorf("the method takes no input %q", path)
		}
		if err := bindings[path].admit(property, row); err != nil {
			return fmt.Errorf("input %q: %w", path, err)
		}
		bound = append(bound, path)
	}
	// A row workspace is submitted only on edit, so it cannot satisfy a required input.
	bound = slices.DeleteFunc(bound, func(path string) bool {
		form := bindings[path].Form
		return form != nil && form.Kind == extension.TerminalFormWorkspace && form.Default.Row != ""
	})
	return input.requireBound("", bound)
}

func terminalPathOverlaps(paths []string, candidate string) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		a, b := jsontext.Pointer(path), jsontext.Pointer(candidate)
		return a.Contains(b) || b.Contains(a)
	})
}

func (b Binding) validateSource() error {
	if b.Form == nil {
		return b.Fill.validateSource()
	}
	if b.Fill != (Fill{}) {
		return errOneSource
	}
	return nil
}

func (f Fill) validateSource() error {
	given := 0
	for _, source := range []bool{f.Value != framevalue.JSON{}, f.Row != "", f.Context != ""} {
		if source {
			given++
		}
	}
	if given != 1 {
		return errOneSource
	}
	if f.Context != "" && !f.Context.Valid() {
		return fmt.Errorf("unknown context %q", f.Context)
	}
	return nil
}

var errOneSource = errors.New("an input comes from exactly one of value, row, context and form")

func (b Binding) admit(property schemaNode, row *schemaNode) error {
	if err := b.validateSource(); err != nil {
		return err
	}
	if b.Form == nil {
		return b.Fill.admit(property, row)
	}
	if err := validateTitle(b.Form.Title); err != nil {
		return err
	}
	if b.Form.Workspace {
		if err := b.Form.admitWorkspace(property, row); err != nil {
			return err
		}
		b.Form.Kind = extension.TerminalFormWorkspace
		return nil
	}
	var asked bool
	b.Form.Kind, b.Form.Options, asked = property.formKind()
	if !asked {
		return errors.New("a form asks for a string, a number, a boolean or one of several strings")
	}
	if b.Form.Default == nil {
		return nil
	}
	err := b.Form.Default.validateSource()
	if err == nil {
		err = b.Form.Default.admit(property, row)
	}
	if err != nil {
		return fmt.Errorf("default: %w", err)
	}
	return nil
}

func (f *FormField) admitWorkspace(property schemaNode, row *schemaNode) error {
	parts := property.properties()
	for _, name := range []string{"kind", "path", "rootId"} {
		if !parts[name].isType(framevalue.SchemaTypeString) {
			return errors.New("a workspace field needs a Runtime locator")
		}
	}
	if value := f.Default; value != nil {
		if err := value.validateSource(); err != nil {
			return err
		}
		if value.Context == extension.TerminalContextWorkspace {
			return nil
		}
		if row != nil && value.Row != "" {
			if path, found := row.property(value.Row); found && path.isType(framevalue.SchemaTypeString) {
				return nil
			}
		}
	}
	return errors.New("a workspace field starts from the current workspace or a row path")
}

func (f Fill) admit(property schemaNode, row *schemaNode) error {
	switch f.Source() {
	case extension.TerminalBindingValue:
		return property.validate(f.Value.Bytes())
	case extension.TerminalBindingRow:
		if row == nil {
			return errors.New("there is no row to read")
		}
		if _, ok := row.property(f.Row); !ok {
			return fmt.Errorf("the row has no member %q", f.Row)
		}
	}
	return nil
}
