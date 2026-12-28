# Feedback

On a finished assistant reply, choose a thumb for a quick rating or open
the feedback editor to rate the reply and leave a comment. Press the selected
thumb in the editor again to keep only the comment. In a Session with
annotations, the latest reply's actions read its rating. Earlier replies
read theirs when the actions receive focus or the pointer. A change in
the Session's annotation count refreshes active rows. Opening the editor
or choosing a quick rating always reads the latest feedback for that reply.
Repeating the same rating leaves the original record in place.

The action captures the Session, settled Item digest and selected provider.
A change supersedes only the same author's feedback on the whole reply.
It retains the comment unless edited, including line breaks and whitespace.
Named assessments survive the change. Each criterion can be `met`,
`partiallyMet` or `unmet`.

The first save uses `ifAbsent`. Later edits name the version they replace.
If another window saves the same rating and comment first, the editor
closes without adding a duplicate. Otherwise, choose between competing
edits to each field. Similar comments highlight the words that differ.
When the windows edited separate fields, review the merged result without
choosing a side. **Continue editing** returns to the combined draft.
Only **Save** submits it against the new version. A
failed read keeps the draft visible and **Refresh** only repeats the read.

The terminal view contributes `/feedback <JSON>`. The terminal captures the
latest finished assistant reply and submits its Session, Run and Item IDs
together with the contributing release. For example, enter
`/feedback {"criteria":{"traceability":"met"},"text":"Sources are traceable."}`.

A compatible rebuild preserves the `flame.feedback.v2` choice. Programmatic
clients send its `resolved` source from `bindings.roles`, the Item’s
`evidenceDigest` as `digest`, and the provider’s JSON value in
`feedback.record.payload`. Runtime records the
submitting owner or exact component separately from the selected provider.

The editor keeps the original input and command key while the outcome is
unknown. Reopening the Session can replace the client. **Check the result**
uses the current component's `feedback.retry` with that same key and input.
The SDK checks the receipt before any replay. The user can read and select
the submitted comment or leave the dialog while the result is unknown.
Both submission and recovery enter `ComponentContext.track` before starting I/O.

Runtime appends the prepared observation and its acknowledgement atomically. The annotation ledger stores opaque JSON, the exact provider, its release and the original references. Session trajectory export reads these annotations and execution evidence at one SQLite cutoff, including after the originating installation is withdrawn.
