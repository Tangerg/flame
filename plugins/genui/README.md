# Generated interfaces

An answer can mix Markdown and A2UI Express. Each top-level `a2ui render`
fence describes one independent surface. A plain `a2ui` fence shows source.

````markdown
Choose how many results to review.

```a2ui render
root = Column([count, send])
$/draft/count = 5
count = Slider("Results", 1, 10, $/draft/count, 9)
send = Button(label, "primary", Event("followup", {message: "Review these results", payload: {count: $/draft/count}}))
label = Text("Review results")
```

You can also reply with a number.
````

## Authoring

The plugin ships [flame-genui](package/skills/flame-genui/SKILL.md).
The selected Skills provider contributes its description to the Run's
directory. The model loads instructions with `load_skill` and optional
[examples](package/skills/flame-genui/references) with `read_skill_resource`.
Edit [instructions](scripts/instructions.md) and the [trusted catalog](contracts/catalog.ts).
Run `make generate` to refresh the Skill from the same component and function
schemas used by the renderer. In an exported author kit, run
`node scripts/generate-skill.mjs` after changing the catalog.

## Rendering and interaction

The Runtime streams and stores the original text. Web and Desktop dispatch
the fence to [GenUIBlock](component/component.tsx). The [Express stream](component/expressSurface.ts)
feeds appended text into the SDK parser and shares the processor with React.
Replacing a prefix starts a new surface. An unchanged block keeps its local
draft while scrolling. Reopening the application reconstructs the initial
view from the answer. Incomplete or invalid blocks expose their source.

The [policy](component/policy.ts) admits a single catalog and one root.
Controls write under `/draft`. Data, including exact quantities represented
as strings, lives under `/data`. Only completed blocks in settled assistant
messages can accept input. Rendering and replay never invoke an action.

- `resetDraft` restores the initial draft.
- `followup` sends only the specified message and payload as ordinary Agent
  input for the captured Session, Run, Item and block. Recover an uncertain
  submission through its original receipt.
- For installed actions the model discovers `genui_operations`, lists methods,
  then selects one by installation, contribution, method and target. A
  successful selection returns an opaque event name. The [resolver](component/recordedOperations.ts)
  reads the earlier Tool record from this installation in the same Run.
  The record pins the source release, contract digest, operation and target.
  Missing or ambiguous records leave the actions unavailable.
- Invoking a query or confirming a command uses the captured route and current
  Runtime authorization. Commands retain their intent through recovery.
  Only operation observations can populate `/data/operations/<id>`.

## Migration and verification

Version 4 replaces the Tool-based presentation format. Rebuild the client,
Runtime and package together and select the new release. Historical Tool
records remain available through the generic transcript inspector. They
are never converted into interactive blocks. No storage rewrite is required.

The [Runtime integration test](../../runtime/internal/bootstrap/plugin_renderers_test.go)
covers Skill discovery, operation binding and replay after restart. Inspect
the `genui-report` conversation and `/lab/a2ui.html` in the
[UI lab](../../apps/web/lab/README.md). The latter accepts `scenario=stream`,
`validation`, `data`, `sources`, `interrupted` or `invalid`. Check native
selection, IME and focus in the actual Host under production CSP.
