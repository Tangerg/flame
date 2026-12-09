package toolset

import (
	"fmt"

	builtincontract "github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	toolcontract "github.com/Tangerg/scope/core/tool"
)

// Scope's file and skill tools describe a generic backend and cannot name
// Flame's limits, workspace or sibling tools, so Flame owns what its agent
// reads about them. The schemas stay Scope's.
type describedTool struct {
	toolcontract.Tool
	description string
}

func (t describedTool) Definition() toolcontract.Definition {
	definition := t.Tool.Definition()
	definition.Description = t.description
	return definition
}

func (t describedTool) Unwrap() toolcontract.Tool { return t.Tool }

const codeIntelligenceNote = "When code intelligence is on, changed files are formatted and new diagnostics are listed in the result."

var readDescription = fmt.Sprintf("Read a text file.\n\n"+
	"Returns the lines with start_line, end_line and total_lines; truncated is true when the %d MiB output limit cut the read short. "+
	"Pass start_line and max_lines to read part of a long file. Files over %d MiB and binary files are refused; use shell for those. "+
	"Read several files in parallel, and find files with glob or grep instead of guessing paths.",
	maxRuntimeReadOutputBytes/filesystem.MiB, maxRuntimeReadFileBytes/filesystem.MiB)

const editDescription = "Replace exact text in a file.\n\n" +
	"Read the file first, then copy old_string verbatim from the read output with just enough surrounding lines to match once; the call fails if old_string is missing or matches more than once. " +
	"Set replace_all to change every occurrence instead. Use apply_patch to create, delete or rename files, or to change several places in one call. " +
	codeIntelligenceNote

const applyPatchDescription = "Create, change, delete or rename files with a Git unified diff.\n\n" +
	"Prefer edit for a change in one place. Use apply_patch to create, delete or rename files, or to change several places or files in one call. Read existing files first so the hunks match their current contents. " +
	codeIntelligenceNote + "\n\n" +
	"Pass plain diff text with a diff --git header per file and workspace-relative paths, without Markdown fences or *** Begin Patch markers, and end it with a newline. " +
	"Each hunk starts with @@ -old_start,old_count +new_start,new_count @@: old_count counts context and removed lines, new_count counts context and added lines. " +
	"Prefix context lines with a space, removed lines with - and added lines with +. Write a rename with rename from and rename to lines, as git diff prints them. Binary files, symlinks and permission changes are refused.\n\n" +
	"Create notes.txt:\n" +
	"```diff\n" +
	"diff --git a/notes.txt b/notes.txt\n" +
	"new file mode 100644\n" +
	"--- /dev/null\n" +
	"+++ b/notes.txt\n" +
	"@@ -0,0 +1,1 @@\n" +
	"+first\n" +
	"```\n\n" +
	"Change its line:\n" +
	"```diff\n" +
	"diff --git a/notes.txt b/notes.txt\n" +
	"--- a/notes.txt\n" +
	"+++ b/notes.txt\n" +
	"@@ -1,1 +1,1 @@\n" +
	"-first\n" +
	"+second\n" +
	"```\n\n" +
	"Delete it:\n" +
	"```diff\n" +
	"diff --git a/notes.txt b/notes.txt\n" +
	"deleted file mode 100644\n" +
	"--- a/notes.txt\n" +
	"+++ /dev/null\n" +
	"@@ -1,1 +0,0 @@\n" +
	"-second\n" +
	"```"

var skillDescriptions = map[builtincontract.Name]string{
	builtincontract.ListSkills: "List the skills available here: saved instructions for specific kinds of tasks, each with a name and description.\n\n" +
		"Call it when a task may have a matching skill, then load that skill with load_skill before following it. When next_cursor is returned, pass it as cursor for the next page.",
	builtincontract.LoadSkill: "Load a skill's instructions by its exact name, then follow them.\n\n" +
		"Use it when the task matches the skill's description. While next_cursor is returned, call again with it as cursor and join the content. Read files the instructions name with read_skill_resource.",
	builtincontract.ReadSkillResource: "Read a file bundled with a loaded skill, such as a reference document or script, as text.\n\n" +
		"Pass the skill name and the path its instructions give, relative to the skill directory. While next_cursor is returned, call again with it as cursor and join the content. Scripts are returned, not run; files that are not UTF-8 text are refused.",
}

func describeSkillTool(skill toolcontract.Tool) (toolcontract.Tool, error) {
	name := skill.Definition().Name
	description, found := skillDescriptions[builtincontract.Name(name)]
	if !found {
		return nil, fmt.Errorf("toolset: skill tool %q has no description", name)
	}
	return describedTool{Tool: skill, description: description}, nil
}
