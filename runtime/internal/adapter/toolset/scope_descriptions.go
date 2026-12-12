package toolset

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	toolcontract "github.com/Tangerg/scope/core/tool"
	"github.com/Tangerg/scope/jsonschema"
)

// Scope's file and skill tools describe a generic backend and cannot name
// Flame's limits, workspace or sibling tools, so Flame owns what its agent
// reads about them. Only description text changes; the schema's structure and
// validation stay Scope's.
type describedTool struct {
	toolcontract.Tool
	description string
	inputSchema jsonschema.Schema
}

type toolCopy struct {
	description string
	parameters  map[string]string
}

func describe(tool toolcontract.Tool, text toolCopy) (toolcontract.Tool, error) {
	definition := tool.Definition()
	schema, err := describeParameters(definition.InputSchema, text.parameters)
	if err != nil {
		return nil, fmt.Errorf("toolset: describe %s: %w", definition.Name, err)
	}
	return describedTool{Tool: tool, description: text.description, inputSchema: schema}, nil
}

func (t describedTool) Definition() toolcontract.Definition {
	definition := t.Tool.Definition()
	definition.Description = t.description
	definition.InputSchema = t.inputSchema
	return definition
}

func (t describedTool) Unwrap() toolcontract.Tool { return t.Tool }

func describeParameters(schema jsonschema.Schema, parameters map[string]string) (jsonschema.Schema, error) {
	if len(parameters) == 0 {
		return schema, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(schema.JSON()))
	// Numbers stay exact: an int64 bound must not round through float64.
	decoder.UseNumber()
	var root map[string]any
	if err := decoder.Decode(&root); err != nil {
		return jsonschema.Schema{}, err
	}
	object := root
	if ref, ok := root["$ref"].(string); ok {
		definitions, _ := root["$defs"].(map[string]any)
		object, _ = definitions[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
	}
	properties, _ := object["properties"].(map[string]any)
	for name, description := range parameters {
		property, ok := properties[name].(map[string]any)
		if !ok {
			return jsonschema.Schema{}, fmt.Errorf("schema has no parameter %q", name)
		}
		property["description"] = description
	}
	described, err := json.Marshal(root)
	if err != nil {
		return jsonschema.Schema{}, err
	}
	return jsonschema.Parse(described)
}

const codeIntelligenceNote = "When code intelligence is on, changed files are formatted and new diagnostics are listed in the result."

var readCopy = toolCopy{description: fmt.Sprintf("Read a text file.\n\n"+
	"Returns its lines with start_line, end_line and total_lines. Pass start_line and max_lines to read part of a long file; truncated is true when the %d MiB output limit cut the read short. "+
	"Files over %d MiB and binary files are refused; use shell for those. Find files with glob or grep instead of guessing paths.",
	maxRuntimeReadOutputBytes/filesystem.MiB, maxRuntimeReadFileBytes/filesystem.MiB)}

var editCopy = toolCopy{
	description: "Replace exact text in a file.\n\n" +
		"Read the file first and copy old_string from the read output. The call fails if old_string is missing, or matches more than once without replace_all. " +
		"Use apply_patch to create, delete or rename files, or to change several places in one call. " + codeIntelligenceNote,
	parameters: map[string]string{
		"old_string":  "Exact text to replace, with just enough surrounding lines to match once.",
		"new_string":  "The replacement text, indented like the text it replaces. Must differ from old_string.",
		"replace_all": "Replace every match of old_string, such as to rename a symbol throughout the file.",
	},
}

var applyPatchCopy = toolCopy{
	description: "Create, update, delete or rename workspace files with a Git unified diff.\n\n" +
		"Read existing files before changing them. Use edit for one exact replacement. " + codeIntelligenceNote + "\n\n" +
		"Use workspace-relative paths and one diff --git header per file. In each @@ hunk, count context lines on both sides, removed lines on the old side and added lines on the new side. " +
		"Prefix context with a space, removals with - and additions with +. For deletions use deleted file mode 100644 and +++ /dev/null. For renames use rename from and rename to. Binary files, symlinks and permission changes are refused.\n\n" +
		`Example that updates one file and adds another:

diff --git a/notes.txt b/notes.txt
--- a/notes.txt
+++ b/notes.txt
@@ -1,2 +1,2 @@
 Tasks
-draft
+ready
diff --git a/log.txt b/log.txt
new file mode 100644
--- /dev/null
+++ b/log.txt
@@ -0,0 +1 @@
+started
`,
	parameters: map[string]string{
		"patch": "Plain diff text ending in a newline. Omit Markdown fences and *** Begin Patch markers.",
	},
}

const skillContinuation = "Copy the entire next_cursor from the previous call, keeping its snapshot and offset together. Omit for the first page."

var skillCopies = map[builtincontract.Name]toolCopy{
	builtincontract.ListSkills: {
		description: "List available skills by name and description.\n\n" +
			"Call it when a task may have a matching skill, then load that skill with load_skill before following it. When next_cursor is returned, pass it as cursor for the next page.",
		parameters: map[string]string{"cursor": "The next_cursor from the previous page. Omit for the first page."},
	},
	builtincontract.LoadSkill: {
		description: "Load a skill's instructions by its exact name.\n\n" +
			"Follow these instructions when the task matches the skill's description. While next_cursor is returned, call again with it as cursor and join the content. Read files the instructions name with read_skill_resource.",
		parameters: map[string]string{
			"cursor": skillContinuation,
			"name":   "The skill's exact name from list_skills.",
		},
	},
	builtincontract.ReadSkillResource: {
		description: "Read a reference document, script or other text file bundled with a skill.\n\n" +
			"While next_cursor is returned, call again with it as cursor and join the content. Scripts are returned, not run; files that are not UTF-8 text are refused.",
		parameters: map[string]string{
			"cursor": skillContinuation,
			"name":   "The exact name of the skill whose instructions name the file.",
			"path":   "The file's path relative to the skill directory, as the instructions give it, such as references/REFERENCE.md.",
		},
	},
}

func describeSkillTool(skill toolcontract.Tool) (toolcontract.Tool, error) {
	name := skill.Definition().Name
	text, found := skillCopies[builtincontract.Name(name)]
	if !found {
		return nil, fmt.Errorf("toolset: skill tool %q has no description", name)
	}
	return describe(skill, text)
}
