# Installed React components

Export the component named by the package declaration. The Host passes a
[captured context](src/index.ts) and the current display locale. A component
can render without a backend.

```tsx
import type { PluginComponent } from "@flame/component-sdk";

export const Summary: PluginComponent = ({ context }) => (
  <p>{context.sessionId ?? "No session"}</p>
);
```

## Build the declared entry

Use `@flame/plugin-build` as a development dependency alongside the
Component SDK. Run this with the source above in `component.tsx`.
Set `output` to the declared package entry and list **all** its exports.

```js
import { buildComponent } from "@flame/plugin-build/component";

await buildComponent({
  input: "component.tsx",
  output: "package/io.github.tangerg.flame/components/component.js",
  expectedExports: ["Summary"],
});
```

Ship the emitted ES module and adjacent module graph together. The
[runtime profile](runtime-profile.json) defines the browser targets, graph
format and modules supplied by the Host, including React and shared SDKs.
The Host supplies the shared UI stylesheet. Rebuild the Host and packages
together when the profile changes. Replacing evaluated code requires a new
window.

The [builder](../build/component.mjs) bundles private dependencies and literal dynamic
imports into the entry. PNGs become data URLs. `?raw` captures UTF-8 text
without running it. Invalid text, computed dynamic imports, Node built-ins
and unresolved dependencies fail the build.

## Follow what the view shows

`useRuntimeSnapshot(context, topics, read, options)` reads once the topics are
watched and again after each change, whoever caused it. It returns the last
`value`, whether it is `loading`, the `error` of the last read or lost
subscription, and `reload`. A view that follows its topics needs no refresh
button. While hidden it holds no subscription and catches up when shown again.

`read` receives an abort signal and the previous value for the same subject.
The last argument is optional. Set `subject` to the identity of what the view
can show, such as an account or period. Changing it clears the value and error
immediately and the new read starts without a previous value. Set `refreshOn`
when another input calls for a fresh read of that same subject, such as a
change in sort order. A refresh can keep the previous value for the same reader.

```tsx
const reports = useRuntimeSnapshot(
  context,
  [contributionTopic(context)],
  async (signal) =>
    (await operations.query(METHODS.list, { period }, signal)).reports,
  { subject: period },
);
```

Keep the last value on a temporary failure. A rejected caller, source or
subscription scope ends access to the previous result. `useRuntimeSnapshot`
and `CursorPager` discard that result and any continuation. Readers that
assemble partial results should check `snapshotWithdrawn(error)` before
reusing earlier data. Keep drafts and pending commands separate.

`SnapshotStatus` uses
`AsyncContent` from `@flame/ui` to show a placeholder on first load. If a read
fails, it explains the error, flags any stale results and offers a retry, or
leads to the settings where the Host knows the cause is put right.
Pass a `placeholder` for a different loading shape or `null` for a quiet
secondary read. Use `status="warning"` if the rest of the view stays useful.
Set `finalFocus` to the field that takes focus when the retry button disappears.
Only the read sets `value`. Subscribe to the topics that can change the data,
including changes made in this view. A command's receipt can arrive after a
later edit. Use it for confirmation, navigation or a draft, never to replace
the observed data. Pass no topics to read something that never changes.

`useLocalFolders(context)` tracks ready local workspaces. Pass its `paths`
to `FolderField`. On an edit, call `select(hostPath)` and keep the resulting
`FolderSelection` with the form or draft. A known folder retains its
workspace ID even if the suggestions change. A path entered for the first
time is resolved on submission. Use `folderLocator(selection)` to address
the selected workspace, a new absolute path or, for an empty field, the
default workspace. Task folders are absent from suggestions because of their
shorter lifetime.

## Write the text

Pass `useTranslator` the catalogs of the component, by locale. The SDK adds
the wordings that mean the same in every view under `common.*` keys, such as
`common.retry`, `common.outOfDate` and `common.commandUnknown`; see
[the catalog](src/locales/en.ts). A component's catalog holds only what is
particular to it. `codeLabels(t)` and `imageLabels(t)` name the controls of
the shared code and image viewers. `importLabels(t)` supplies the picker and
drop messages for `ImportField`. `modelOptions(models)` offers models in a
`Select` and adds the provider or ID where two would read the same.
`localizedText(text, translations, locale)` picks what an author published for
the reader, such as the title of a plugin from `plugins.list`.
`providerDisplayName(id)` names a model provider, and `useProviderGlyph(id)`
returns the mark that the Host has for it.

For a `unified` comparison from `readDiff`, pass each file to
`workspaceReviewFile(file, t)` for `ReviewBody`. The change record determines
the name, sides, status and default fold. Keep the original patch for copying.

Keep the error of a read or a command as it was thrown, and word it where it is
shown. `failureText(error, t)` says why in the reader's language, or in the
words of the plugin that refused. `problemText(problem, t)` does the same for a
problem that the Runtime has recorded, such as the outcome of a Run. The Host
has the words for every code of the Runtime, so a catalog needs none for them.

The Host supplies these words, its provider marks and the way to its settings
through `@flame/component-sdk/host`. That entry is not for components.

## Choose a placement

Declare the component's scope and placement together. Supply an English
`title` and optional `localizedTitles` for entries visible before code loads.
Use `locale` with `useTranslator` and formatters for mounted content.

| Need                                        | Placement or selector                                                                                                                                                                           |
| ------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A navigable view                            | `workspaceView` or a client-scoped `projectView`; a `material` names what the view shows, for plugins that depend on this one. A known one, such as `diff`, has a place and an icon in the Dock |
| A settings page                             | `settingsPane`; a known `settingsIntent`, such as `hooks`, places it with the settings of that kind                                                                                             |
| An action on captured changes               | `workspaceChangesAction` targeting a workspace view in this release                                                                                                                             |
| An action on a selected Session             | `sessionAction` with `context.sessionTarget` and `SessionActionInput`                                                                                                                           |
| Session context                             | `sessionSummary`, `transcriptRail`, `transcriptSearch` or `goalEditor` with its declared workflow                                                                                               |
| The plan at work                            | `composerStatus` receives the steps and stands above the composer while one of them is open. The conversation leaves out the calls that set them                                                |
| A small control next to the model picker    | `composerToolbar`, with `client` scope also in a new Session. Draw nothing while there is nothing to say                                                                                        |
| An appearance editor                        | `customThemeEditor` for the selected installation                                                                                                                                               |
| An interactive block in an assistant answer | `assistantBlockRenderer` with `session` scope and an exact `markdownFence` selector                                                                                                             |
| A file or recorded Tool result              | `fileExtension`, `builtInTool`, `resultShape` or `pluginTool` with the name of one of the plugin's own Tools                                                                                    |
| A background registration                   | `clientEffect` per installation or `sharedClientEffect` once per package and contribution in the workbench                                                                                      |
| A component supplied to another package     | `export` through a declared point value                                                                                                                                                         |

Choose the props for the capture. `SessionComponentProps` exposes the
captured history, session reads and authorized commands. A
`ToolResultComponentProps` renderer receives the original result and can
read only that Item. A `pluginTool` renderer matches the installation,
release and declared name recorded with the Tool. The generic inspector
keeps earlier results readable after a release change. A declared
contribution can additionally supply bound operations.
`PluginComponentProps` defaults to the workbench context for client and
installation components. A component never receives the host's transport
or permission to manage its installation.

Read `toolResult.editedArgs` when present to display what the owner approved
in place of the proposal in `toolResult.args`. The result and the status tell
what was applied.

Workspace declarations list distinct `resources`. Use
`WorkspaceComponentProps<"changes">` for a diff viewer. Compose independent
resources for a wider workflow. For example, a task view can use
`WorkspaceComponentProps<"repositories" | "tasks" | "taskSessions">`.
The host resolves the exact enabled release
and restricts each nested use to its ancestors. The SDK projects the
delegated `runtime.describe` methods. The Runtime checks the captured
target again on every request.

| Resource       | Granted operations                                                          |
| -------------- | --------------------------------------------------------------------------- |
| `files`        | List, search and read files of the captured workspace                       |
| `changes`      | Read changes and diffs of that workspace                                    |
| `repositories` | Resolve an explicit host path, inspect a checkout and look up one workspace |
| `tasks`        | Read, create, preview, hand off, release and observe tasks                  |
| `taskSessions` | List or start sessions only in ready task workspaces                        |

Only a workspace view can request cross-workspace resources. A changes
action receives `changes`. Workspace navigation for a task session checks
the selected task and Session again before opening the view.

File renderers receive `FileComponentProps`. The host captures the workspace,
path and file version in `file.source`. Pass only read options to
`context.runtime.files.read`, such as `{ mode: "text", focus: { line: 42 } }`.
`content.read` requires an authorized file reference.
A file grant cannot open another workspace, run commands or subscribe to a
catalog. Nested uses remain bound to the live parent chain. A context change
creates a distinct command identity even for the same release and component.

## Render an assistant block

Use a selector such as `{"kind":"markdownFence","name":"widget"}`. Only an
assistant text block with a top-level `widget render` fence selects it.
Ordinary code examples, user messages, reasoning, excerpts and Tool output
continue through their normal readers. While the plugin registry loads,
an unresolved fence shows a loading indicator. Once discovery settles,
the client shows source if the renderer is missing, ambiguous or unavailable.

Receive `SessionComponentProps<AssistantBlockInput>`. The Host supplies the
full body so far as `input.text`, the language, a stable block ID, a `closed`
flag and a message status of `running`, `complete` or `incomplete`. The ID
is local to the message. Use `input.identity` as a WeakMap key for drafts
across virtualized mounts. The Host scopes it to the transcript, Session,
history, Run, Item, text block and fence. A replacement prefix starts fresh.
Never retain a mount's capabilities with a draft or treat replay as user input.
Wait for a closed, complete block and a user gesture before submitting
through `context.interaction`. Use `context.message` for the original message.

## Keep work with its owner

- Use the captured `project`, `workspace`, `sessionId`, `sessionTarget`,
  `file`, `message` or `toolResult` for this mount. Optional capabilities depend on
  placement and Host support. Never retarget an in-flight action from current
  navigation. A locale change alone keeps the capture alive.
- A Tool result component receives the captured argument object in
  `context.toolResult.args` and the original value for its reader in
  `context.toolResult.result`. Strings are literal text. Use
  `recordedResultText` from `@flame/component-sdk/recorded-result` for display
  and copy. Read search totals and coverage from `search`, and file counts
  from `changes.length` when present.
- A Session action calls `input.close()` on cancellation or confirmed success.
  The Host dismisses the dialog and restores focus to its opener.
- Message actions receive `SessionComponentProps<MessageActionInput>`.
  The Host supplies `input` while the action row is pinned, pointed at or
  focused. Its `annotationCount` is for the whole Session history. A change
  can invalidate a displayed annotation, but only the captured Item's
  trajectory can identify it. Keep the version that an open edit started from.
- A transcript rail receives `messages` and `navigation`. Render controls
  within the reading margin and use the supplied layout and reveal functions.
  For continuous pointer movement, use `navigation.reveal(id, { instant: true })`
  to keep the transcript under the pointer. Leave ordinary jumps to the Host.
  The Host hides the margin when the conversation narrows.
- A transcript search calls `requestComplete` while open and releases it on
  close. If the search keeps a visible hit in place during reflow, pass a
  predicate reporting when it does so. The Host then leaves that passage
  to the search. Give `reveal` the bounds of the passage that should fit
  and the `centerY` of the matched words, in client coordinates. Use
  `center` for an explicit jump or `targetY` to retain a position on resize.
- Start I/O inside `context.track(signal => ...)`. Honor cancellation and
  return the whole promise. `context.signal` ends local observation when
  the mount retires. Runtime still owns previously accepted commands.
- A read whose connection is lost is asked again until it is answered or its
  signal ends, so a read fails only when the Runtime refused it. Commands and
  streams are never repeated: use their original key.
- For state that must survive closing a view, `defineComponent(source => View)`
  creates a synchronous, I/O-free owner for the acquired component. Release
  retained data when `source.signal` ends. Before sharing that state with another
  mount, call `requireComponentSource(source, context)`. Keep ordinary state
  in React.
- A project view closes when its reader goes to a Session. Keep a text they have
  not sent yet with `const [draft, setDraft, issue] = useKeptState(context, name, parse)`.
  The view captures the key and parser on mount. Opening a view never writes
  the parsed value back. Another release may have written it, so return
  `undefined` from `parse` for unrecognized data. Use a functional update
  to change only the entries you own, including when confirming a command.
  For many separately keyed values, or one that several components of the
  plugin share, `useKeptRecords(prefix, parse)` reads and updates individual
  records under an installation-specific prefix.
  Render `<KeptStateNotice issues={[issue]} t={t} />` where the user works.
  A failed write stays in the open view. Retry checks for a different
  stored value before writing and leaves it alone if it has changed.
- For independent reads that can supersede one another, `SnapshotReads.run`
  publishes only the active answer for each key. Pass the signals of its
  owners. Use `clear()` to cancel the group when access ends.
- `useRuntimeSnapshot` covers a view's reads. If a change arrives during a
  read, the next read receives the last successful result as `previous`
  even before the view has rendered it. Outside React,
  `observeRuntimeSnapshot(context, request, read, failed)` subscribes before
  reading and returns a disposer. An unavailable stream still permits an
  initial read. A refused scope cancels the read signal before reporting the
  failure. Discard protected data in the failure callback.
  Both observers subscribe again after a lost connection and read once more;
  any other subscription error is reported separately. Use `watchRuntimeTopics`
  when work requires a live subscription. Reconnection keeps the original
  topics. To change the scope, start a new subscription. If the initial
  callback throws, the observer releases its subscription before propagating
  the error.
- `keepConnected(connect, signal, lost)` does the same for a stream of the
  plugin itself. `connect` calls `live` with what arrives. After a lost
  connection, `lost` says that what is shown may no longer hold, and `connect`
  runs again. Any other failure rejects.
- Use one `CursorPager` per captured query, `move` for navigation and `refresh`
  for invalidation. Use `ResultPager` from `@flame/ui` with
  `labels={pageLabels(t)}` for the list. Import `PageDirection` from the same
  UI package. Pass `start={{ page: read.cursors.length, first }}` with a ref
  to the first visible record to continue reading there after a page turn.
  A refresh or a failed request leaves the reader in place. A retry retains
  the previous error until it settles, so the retry button can stay focused.
  Set `labels` to
  name the directions when a page moves through time. Pass a direction as
  `loading` to mark just that button as pending while both stay locked.

## Call an installed contribution

Declare the component's `contribution` to receive `context.binding`.
[bindOperations](src/operations.ts) captures that binding, the owner's exact
generated `CAPABILITY_JSON` and a target matching the method's scope. Pass
the descriptor unchanged. For an installation-scoped contract with generated
method maps, use the installation ID from the binding.

```ts
import { bindOperations, type OperationContext } from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "./methods.generated";

export function operations(context: OperationContext) {
  if (!context.binding) throw new Error("missing contribution binding");
  return bindOperations<MethodInputs, MethodOutputs>(context, CAPABILITY_JSON, {
    scope: "installation",
    reference: context.binding.installationId,
  });
}
```

Use `query` for reads and `command` for edits against the inspected revision.
For streaming methods supply the generated chunk map as the third type
argument. `queryStream(method, input, consume, signal)` and
`stream(intent, method, input, consume, signal)` await each consumer before
returning the final output. Honor the signal passed to the consumer.

Keep the command handle and its key until confirmed. In a view,
`useCommands(context, operations, methods)` returns those that nothing has
settled yet, also after a remount, and `useOriginalCommand(context, author)`
the one of an `authoring(name)` intent. Elsewhere project `commands(method)`
and subscribe with `subscribeCommands`. Only recoverable entries
allow `recover()` and `retire()`. Recovery reads the original route and
receipt, including a stream's final result without chunk replay. Retirement
requires Runtime confirmation that dispatch never occurred. Missing evidence
leaves the action unresolved. Never resubmit the current draft to check it.

Use `observeRecovery` to hear what a later check finds out about a particular
command. An ordinary answer reaches only its caller, who then releases the
observer. Use `authoring(name)` for a stable editing intent. Branch on
`isErrorType` or `OperationFailure` and show any other reason with
`failureText(error, t)`.

`CommandStatus` shows the command's refusal or offers to check its result
while `unanswered`. Pass `explain` for a plugin's refusal codes, and `remedy`
for a failure that something else than a retry settles. Use
`ResultCheck` alone when refusals are already shown on fields. Give it the
original error and a `check` that looks up the original command. Omit `check`
when the form already offers that same action in its footer. A missing
reply leaves the outcome open. A check can report a pending or expired
result, or a failure of the lookup itself. Set `unconfirmed` to name
what the user is waiting for when the receipt has no further details.

For a destructive action, capture the version with the record when opening
the dialog and send only that version. Pass `confirmationIssue(t, original,
current, conflict)` to `ConfirmDialog.invalidated` when no command is pending.
Use the full list for `current`, independent of a search or filter. A revision
refusal can invalidate the confirmation before the updated list arrives.

## Use Host capabilities

- `views.open` and `views.href` address this installation's views.
  `views.reference` returns a shareable link or `undefined` when the full
  target cannot be shared. Offer a copy action only for a returned link.
  A quote can still include the selected text without a link.
  Use `openRelatedMaterial` for a declared dependency.
  `openSession` reports `opened`, `missing` or `superseded`.
  `useSessionOpener(context, t)` opens one from a control and keeps the
  words for a deleted Session or a failure. Use `captureFocusReturn` when
  opening a temporary surface.
- `const [target, goTo] = useViewTarget(context)` is the place that this view
  shows. A link sets it before the first paint. `goTo` changes it from within
  the view and keeps the address in step. Read the text in the render instead
  of copying it into state. Use `views.subscribeTarget` alone for a target that
  asks for an action, such as opening a page.
- `views.focusWhenOpened(field)` puts the caret into the field where work in a
  view begins, such as an address or a command line, whenever the user opens
  the view. Call it in an effect once the field can be used, and return its
  result, which ends it. A user who has pressed a key or the pointer since
  opening the view keeps their place. Leave it out of a view that is read
  first.
- `views.openSettings(page)` opens this plugin among the others for `"plugin"`,
  its own settings for `"configuration"`, or else the page with that
  `settingsIntent`. Where a failure is settled there, offer
  `settingsAction(context, page, t)` as the action of a `Notice` or as the
  `remedy` of a `CommandStatus` or `SnapshotStatus`.
- A link to a page outside Flame opens in the browser of the user, also from
  the desktop window. It does not matter whether the user or code follows it.
- `registerMessageSearch` answers the workbench search with messages, from one
  client effect at a time. Return at most one message per Session, the best
  first, with the passage on one line and its words as spans in UTF-16 units.
  The Host shows them under the current Session titles and opens the message
  at its first found word. Set `incomplete` while some Sessions are still
  missing.
- For a session picker, `createSessionSearchCatalog` in
  `@flame/component-sdk/session-search` takes the entries and a function
  that names a worktree from its short code. Set `worktree` from the
  workspace kind. Each call to `matches(query, limit)` returns up to that
  many matches, twenty by default, with title matches first.
- Use `workspace.workspaceId` for Runtime operations. The Host resolves a
  newly selected directory once. Its `hostPath` is a display or local Host
  path and cannot establish the identity of the captured directory.
- `workspaceFiles` exposes Host file actions for the captured workspace.
  Its `useSearch` finds files by name anywhere in the directory.
  A file renderer receives the immutable `file.source` with its workspace
  ID, relative path, and version.
  `saveFile({ filename, mime, bytes })` reports `requested` for a browser
  download request, `saved` for a confirmed write or `canceled`. A transfer
  cannot change the producer's revision or approval.
- `composer.addReference` attaches text to the captured draft and `addImage` a
  picture. Both take the user there, also from a dialog that closes with the
  same command. `composer.references` holds references a component keeps
  current, such as comments still being written. `put` adds one under an ID of
  the component's own or updates it in place. Sending the draft or removing the
  reference from it ends the hold, which `has` reports. Write code or output
  as `codeReference(text, origin)` of `@flame/component-sdk/view-reference`, so
  that the Composer shows it as code and the model can tell where it ends.
- Render captured results with `@flame/component-sdk/recorded-result`.
  `CommandOutput` is the card in which Flame shows a command. Give it the
  lines of `terminalLines(text)`, or those a `TerminalText` has read so far
  while the command still writes. `prompt` takes the place of `$` for input
  to another program than a shell.
  `interaction.submit` sends Agent input referring to the original Run and
  Item. An `accepted` submission identifies the new input. For `unknown`,
  keep the key and call `recover()` on the original submission. Subscribe
  with `interaction.subscribe` and read `interaction.pending()` on mount
  and changes. A background answer to an unknown receipt also passes its
  resolution to the listener. Only `accepted` confirms delivery. For an
  explicit check, use the result of `recover()`. While observing, wait for
  the receipt. After remounting
  the same assistant block in the same Runtime, use the current mount's
  pending handle to recover an unknown receipt. A retired mount cannot
  submit or recover. Never submit a second input for an unknown receipt.
- `registerComposerSlashCommand` offers a command to the Composer, from a
  client effect for every Session or from a `composerToolbar` for the Session
  or folder that the message is for. Without `run`, choosing it writes the
  command and the text goes to the model. With `run`, sending it calls the
  component instead. A command without `run` never takes the name of one that
  has it and stands below it in the list. The description is one short line.
  The draft stays until `accept()`, so a refused command loses nothing.
  A thrown error is shown as a notification.
- Client effects register commands, slash commands, text-selection actions
  and Session reviews through the context. Return the unregister functions
  on cleanup. Commands receive the Session ID at dispatch or, on the new
  Session page, the selected `draftWorkspaceId` if there is one. Use that
  target even if the user navigates while choosing a file.
  `subscribeRootRunSettlements` observes settled Runs.
  `notifications` owns system authorization and delivery.

## Compose installed components

The consumer declares a point and calls `context.compose({ pointId, target,
attributes, order, input, children })`. Contributors supply `{ component,
props }` through `pointValues`. The component ID names a local `export`.
`PluginComponent<Input, Props>` receives the consumer's `input`, the point
value's props as `contribution` and any React `children`.

Use `context.runtime.bindings.point({ owner, pointId, target, attributes })` to
read eligible contributions in stable source order. The owner is the component's
own `{ installationId, release }`. Re-read after a `bindings` invalidation.
Omit `order` for canonical collections. For explicit composition pass the
returned `Source` objects, including their release and contract digest. Choose
one for selection (`[]` clears an optional choice) or supply every eligible
source exactly once for an ordered collection or decoration.

Runtime resolves applicability, membership, release and order. Collections
append contributions after children. Selection renders the chosen contribution
or the permitted empty alternative. Decoration wraps children outermost first.
Each contributor keeps its own binding and inherits the captured target.
Required absence, stale bindings, missing context and cycles fail explicitly.
