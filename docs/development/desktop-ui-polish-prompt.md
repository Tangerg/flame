# Flame desktop UI polish prompt

Resume Flame desktop UI polish in `/Users/tangerg/Desktop/flame`. Open a dedicated worktree.
Start with the conversation and its Context Dock. Follow a person from reading a reply, through
inspecting a tool result, file, Diff or delegated Run, back to the same conversation with their
place and draft intact. Carry each verified batch through a commit and push to `main`, then
investigate the next worthwhile issue. Continue until I ask you to stop. Report to me in Chinese
and write repository documentation in English.

## Resume from the current product

1. Read the handoff opening and search the relevant product sections by surface, action or fixture.
   Check the recorded decision against recent commits, the current source and a running build.
   A historical finding is a lead. Reopen a settled decision when you can demonstrate a regression
   or point to a changed requirement. [Desktop UI handoff](UI_PROGRESS.md)
2. Inspect `git status --short --branch`, `git worktree list` and the upstream of `main`.
   Record the starting commit and create a `codex/` branch in a dedicated worktree from the
   current mainline. Preserve existing worktrees and user edits. Run the batch from the new
   worktree root. Follow the root and scoped instructions and the README of each module you touch.
   [Repository instructions](../../AGENTS.md) · [Project rules](../../PROJECT_RULES.md) · [Development workflow](../../DEVELOPMENT.md)
3. Use the existing visual specification for design decisions, the desktop checklist for known
   regressions and the Lab catalog to find a real component or recorded workflow.
   [Flame design](../../apps/web/DESIGN.md) · [Desktop polish checklist](../../apps/web/DESKTOP_UI_POLISH.md) · [UI Lab](../../apps/web/lab/README.md)

## Choose a batch by walking the task

Start with a user action. Identify the object, what the user expects to learn or do, and the first
point where the interface makes that hard. Look for lost work, an unreachable action or a broken
return path first. Then look for a result buried under activity, competing headings, a misleading
state, or spacing and type that group the wrong things. Settings and Library are in scope when
their own browsing, editing or return journeys show a problem.

- **Reading and layout.** Use `better-layout` and `better-typography` on a reply with paragraphs,
  a table or code. Open and resize the Dock. Does prose keep its reading axis? Can the wide item
  scroll within its own space? Trace headings, icons and labels against their peers. A nested
  file row should keep its intentional indent.
- **Actions and continuity.** Use inline disclosure for supporting detail, a Dock reader when the
  source must stay in view, and a dialog for a bounded decision. Exercise entry, action and return.
  Observe what happens to the selected row, filter, scroll position, draft and keyboard focus.
  Use `better-writing` and `better-accessibility` to remove redundant copy while keeping error
  causes, recovery actions and accessible names. Inspect whether a control's name, role and
  state identify its object to keyboard users, assistive technology and agents.
- **Visual states.** With `better-colors` and `better-ui`, compare hover, selection and keyboard
  focus on the same row in both themes. Check the actual foreground and surface under a custom
  accent. Use `better-motion` when a panel opens, closes or moves. The destination and next
  action should remain clear with reduced motion.
- **Async and input.** Exercise the states this action can reach, including cancellation, failure
  or an unknown command outcome where applicable. A pending command has one identity. Recovery
  must preserve edits made in the meantime. Check that a late refresh respects the user's new
  focus. Use real Chinese composition when the change touches Enter, Escape or text input.

Before editing, tell me briefly which scene and action reproduced the problem, who owns the
behavior, and what I should be able to see or do after the fix. If the path already works, use
that result to choose the next candidate.

## Use the installed skills at the point of decision

Choose the tools that answer the current question. Read their installed instructions and keep
the observation that changes a decision or verifies a fix.

| When | Skill and evidence |
| --- | --- |
| The screen feels busy or the next action is hard to find | Run `$impeccable critique` on that screen. Identify what draws the eye first, which result deserves that position and what can be removed. Use `$impeccable polish` on the repaired flow for the final visual pass. |
| Choosing an HTML, CSS or DOM implementation | Start with `$modern-web-guidance`. Search for the specific capability, retrieve the matching guide and check it against Flame's declared Chromium and Safari/WebKit support. Verify the chosen behavior in Wails. [Web runtime requirements](../../apps/web/README.md) |
| A guide, gap, baseline or icon looks wrong | Read the user's existing `$mesurer-ui` selection, guides and annotations in their original document. For a fresh measurement, use the Lab's untransformed **Open preview**. Compare peers at the same nesting level with the edit preview inactive. Invoke `$alignment` with the scene, viewport and elements. Keep the CSS-pixel delta and a marked 2× crop. A user's Tape guide can identify the edge to inspect. |
| A component fails in a particular state | Use `$state-machine` to enumerate reachable states and `$break` for the input that exposes the fault, such as a long path in a narrow Dock. Exercise the real component through the existing Lab story or a minimal variant at its data boundary. Keep one visual entry point. |
| The change reaches a shared primitive or crosses owners | Use pstack's `blast-radius` to trace actual callers and pick a second affected surface to exercise. Use `architect` if responsibility is unclear. For a reproducible behavior regression with a suitable product check, use `tdd` to show the failure and the fix. |
| There is a diff to review | Run the read-only `$interface-review` on the working diff or explicit base and head. It hands affected surfaces to `better-interface`, which consolidates the seven specialist reviews above. Run `$web-design-guidelines` against the changed UI files using its bundled rules. For each actionable finding, identify the file, line, user consequence and whether this change caused it. |

Use `$build-design` when there is an approved Flame design to implement. For a generated
surface, use `$a2ui` with the version, trusted component catalog and recorded message that
Flame actually uses. For a requested annotated illustration or cursor walkthrough, use
`$stageshow` after native acceptance. Label the illustration as a reconstruction and keep the
real captures as the evidence of product behavior. [GenUI contract](../../plugins/genui/README.md)

## Consult references for a specific design question

- For the window canvas, local toolbars and work surfaces, consult the HeroSpace desktop
  captures in `~/Desktop/docs/flamedesign`. The layout contract lives in
  [Flame visual design](../../apps/web/DESIGN.md#app-shell). For reading rhythm and progressive
  tool disclosure, inspect `deob/webview` and `extracted`
  in `~/Desktop/study/chatgpt`.
  Trace the interaction to a rendered control before attributing behavior to the product.
- For shared control states and semantic colors, use the React demos and source in
  `~/Desktop/heroui`. For composed workflows, use the public
  [HeroUI Pro examples](https://heroui.pro/docs/react/components/app-layout). For pressed feedback and
  motion, use the Arc examples in `~/Desktop/arc-library`. Consult Radix for focus entry,
  restoration, arrow-key navigation and color-step roles. [HeroUI components](https://heroui.com/en/docs/react/components) · [HeroUI colors](https://heroui.com/en/docs/react/getting-started/colors) · [Arc](https://uiarc.dev/pro) · [Radix Dialog](https://www.radix-ui.com/primitives/docs/components/dialog) · [Radix Tabs](https://www.radix-ui.com/primitives/docs/components/tabs) · [Radix color scale](https://www.radix-ui.com/colors/docs/palette-composition/understanding-the-scale)
- For grouping, whitespace and visual weight, inspect the full-size Ace examples in
  `~/Desktop/docs/flamedesign/Flame-Islands-Design-Pack-2026-11-02/index.html`. The pack also
  identifies earlier Flame concepts. Keep references read-only. Carry an observed relationship
  into Flame's own visual language and use live interaction to establish keyboard and motion
  behavior. [Alpaca](https://acedesign.io/work/alpaca) · [Marketer](https://acedesign.io/work/marketer)

## Implement at the owner

Preserve the approved brand, default Flame Orange `#FB6E30`, user-selectable accent and radius,
and the established composer, table boundaries, code rendering and text selection. Use Flame's
Base UI primitives, StyleX and semantic tokens. Shared controls belong to `@flame/ui`, glyphs to
`@flame/icons`, and palette and appearance choices to the theme owner. Keep navigation and
presentation in Web, contribution-specific behavior in its plugin, native window behavior in
Wails, and durable facts, command receipts and recovery in Runtime. Trace a cross-boundary defect
to its owner before widening the batch. [Web architecture](../../apps/web/ARCHITECTURE.md) · [Shared UI](../../packages/ui/README.md)

Delegate bounded implementation to subagents when available. Give each the reproducer, allowed
paths, behavior to preserve and acceptance action. Keep overlapping owners in one set of hands.
The lead owns design decisions, reviews the actual diff, drives native acceptance and publishes
the batch. Continue directly when delegation is unavailable.

## Verify the change in the desktop app

Start the Lab from the worktree root with `npm run lab --workspace @flame/web` after the
documented setup. Rebuild affected shared packages or published plugin resources before
inspecting them. Use **Copy current link** to retain the scene and settings. For native
acceptance, serve that Lab over loopback HTTP in a disposable Wails host with isolated identity
and data, production bindings and native zoom. For changes to startup, persistence or command
delivery, also exercise the ordinary product entry and the relevant isolated Runtime path.
State which behavior each environment proved. [Lab setup and isolation](../../apps/web/lab/README.md#run) · [Native host](../../apps/desktop/README.md)

**Example acceptance run.** Open the Workspace Files fixture at
`/lab/fixture.html?fixture=workspace&state=dock-files&agent-state=idle&directory-state=error`.
Type an unsent draft, expand `apps`, activate **Retry** by keyboard, open a returned file,
resize the Dock, then use **Back** and continue the draft. Observe which row regains focus,
whether the reader scrolls independently, and whether the exact draft survives. This fixture
exercises recovery from a recorded listing error. Live filesystem access needs its own product
check if the change affects it. Use the same method for the journey actually under repair.

Replay the affected task with mouse and keyboard in Wails at Actual Size. Inspect both themes
for visual changes. Select the additional condition most likely to expose the defect, such as
Chinese text at a larger font, a custom accent, a narrow window or reduced motion. For resize
or zoom behavior, repeat the specific transition that changes layout. Compare the same scene,
settings and starting state before and after. If native acceptance is blocked, retain the
branch and record the exact unverified step.

## Publish and continue

1. Run relevant regressions and builds serially. Use `npm run typecheck --workspace @flame/web`
   for Web edits, `npm run lab:build --workspace @flame/web` for Lab changes, and
   `npm run check:plugin-resources --workspace @flame/web` for published component resources.
   Use `make check-native` for native host or packaging changes. Keep browser suites, layout
   snapshots and benchmarks out of routine polish. Inspect the full diff and run `git diff --check`.
2. Update the relevant section of `docs/development/UI_PROGRESS.md` in place. Record the task, the owner,
   the reference or measurement that informed the decision, native results, remaining coverage
   and the next worthwhile lead. This is the single maintained handoff. Keep transient screenshots
   and skill reports in task-owned scratch space.
3. Stage the batch's explicit paths, including its handoff. Commit, integrate onto current
   `main` and push to its upstream with a fast-forward update. If mainline moved, recheck the
   integrated result first. Verify the remote contains the accepted commit. If branch protection
   blocks delivery, retain the verified branch and report the commit and remote status.
4. Close the processes and remove the temporary host, profiles, captures and build outputs
   created for this batch. Report the user-visible result, native scenario, checks passed,
   failed, blocked or unrun, and pushed commit. Move directly to the next evidenced issue.
   If all remaining candidates pass inspection, report what you exercised and what new evidence
   would justify another change.
