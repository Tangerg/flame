# Open upstream framework issues

## A2UI parser dependency

The locked `@a2ui/react` and `@a2ui/web_core` 0.17.0 packages still resolve
`zod@3.25.76`. A2UI needs to move its parser and React peer dependency to
a release covered by the fix for [GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5).

Retest the installed GenUI catalog and bounded document admission when that
dependency advances. Until then, Flame bounds input bytes, JSON nodes, and
depth at the [GenUI document boundary](../../plugins/genui/contracts/document.ts).

## TanStack Hotkeys recording guard

The [recording guard](https://github.com/TanStack/hotkeys/blob/main/packages/hotkeys/src/_recording-guard.ts)
keeps a captured key pending if WebKit drops its release. A new press of the
same shortcut can then be ignored after recording ends. The
[Web build](../../apps/web/vite.config.ts) clears that pending entry on a new
non-repeating keydown and preserves the guard for repeats.

Remove the transform when the selected release handles that press itself.
Verify in the packaged macOS app by recording Command+K, canceling its
reassignment, and immediately pressing Command+K to open session search.

## Scope model tool schemas

Scope `jsonschema` derives each Go tool schema with the root type repeated
under `$defs` as an encoded `go_…` name, and every `int64` field adds an
`allOf` range overlay. Measured on the 18 direct built-in tools (2026-12-09),
these parts were 13,340 of 24,394 schema characters, about 56%. Every model
request carries them, and the encoded names give the model nothing to read.

Scope should emit the compact model schema: an inline root, `$defs` only for
shared or recursive types under readable names, and integer bounds as plain
`minimum`/`maximum`. Flame does not rewrite Scope schemas. Re-measure the
direct tool declarations after the Scope release that changes this.

## Scope MCP tool titles

Installed Tools declare an MCP `title`, such as deliverables' "Create a
document", but Scope drops it on both sides. `tool.Definition` has no title,
so a Go server's `RegisterTools` cannot publish one, and `DiscoverTools`
keeps only the name, description, schemas and annotations of a remote Tool.
The transcript therefore labels a plugin call by its model name, such as
`deliverables_create`.

Scope should carry the MCP title in `tool.Definition` and through discovery.
Then Runtime can record it with the Tool reference and the transcript can show
it. Do not list a server's Tools a second time to recover the title.

## Scope file and skill tool errors

Flame writes the descriptions of Scope's `read`, `edit`, `apply_patch`,
`list_skills`, `load_skill` and `read_skill_resource`, and of the parameters
whose Scope text misleads the model, in the
[toolset adapter](../../runtime/internal/adapter/toolset/scope_descriptions.go).
The web plugin declares its own `web_search` and `web_request` inputs for the
same reason. Errors still come from Scope v0.68.0 and start with package
prefixes, such as
`fs.edit: fs: mutation rejected without changes: old_string not found in README.md`
or `skills: skill not found: file does not exist`, ahead of the reason the
model needs.

The agent's own refusals have the same shape. Calling a deferred tool before
loading it returns `tool batch was not executed: tool "load_skill" is not
available`, without saying that `search_tools` loads it, and an invalid
argument returns the validator's trace, such as `jsonschema: instance
validation failed: jsonschema validation failed with
'urn:scope:json-schema#' - at '/result_id': 'nope' does not match pattern
'^[A-Z2-7]+$'`.

Scope should return tool errors that lead with the reason and, for an unloaded
tool, name the loader. Recheck a rejected `edit`, a missing skill, an unloaded
tool and an invalid argument after that Scope release, and drop the Flame
descriptions the new Scope copy makes unnecessary.

## Scope tool schema compilation

`tool.Definition.Validate` compiles the tool's JSON Schema each time it runs,
and `chat.Request` validation and `tool.Definition` JSON encoding and decoding
each call it. A CPU profile of Runtime's long-run compaction tests (2026-12-10)
spent 6.7% of samples in `tool.Definition.compile`, all of it recompiling
schemas that had not changed.

Scope should compile a definition's schema once, when the definition is
constructed or decoded, and reuse it. Re-profile
`TestRuntimeCompactsDuringOneLongRunBeforeTheNextMainModelCall` after the
Scope release that changes this.

## Scope history projection

`interaction.HistoryProjection` walks the complete Run log for every
`SettledResults`, `ToolTranscript` and `DelegateAttributions` read. Runtime
reads settled results after each tool settlement, so one long Run does work
quadratic in its log length. The same profile spent 8.5% of samples in these
walks. Scope already caches decoded dispatches; it should also extend the
projection from the last projected entry instead of refolding the log.

## Frame browser control pump

The `@frame/sdk/browser` control pump drives each component realm by polling
the Runtime plugin control endpoint, waiting `intervalMilliseconds` between
polls. Flame publishes 100 ms through `pollIntervalMilliseconds`, so every open
realm issues about ten control requests per second while idle. Frame needs a
push channel, such as a held long poll or a stream, for control messages.

When Frame provides it, remove `PluginBrowser.PollInterval` and the
`pollIntervalMilliseconds` session field, then retest component realm latency
and the idle request rate.
