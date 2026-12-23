# Feedback

The installed Web message action prepares a reaction and captures the Session,
settled Item digest and selected release before dispatch. The Feedback provider also
accepts assessments for named criteria. Each criterion can be `met`,
`partiallyMet` or `unmet`. The provider validates the observation and
preserves authored text and the original decision.

The terminal view contributes `/feedback <JSON>`. The terminal captures the
latest finished assistant reply and submits its Session, Run and Item IDs
together with the contributing release. For example, enter
`/feedback {"criteria":{"traceability":"met"},"text":"Sources are traceable."}`.

Existing installations need the current `flame.feedback` release and an
explicit provider selection for `flame.feedback.v2`. Programmatic clients send
the selected source from `bindings.roles`, the Item’s `evidenceDigest` as `digest`, and the provider’s JSON value in `feedback.record.payload`. Runtime records the
submitting owner or exact component separately from the selected provider.

Both the first submission and an original retry enter `ComponentContext.track`
before starting I/O. The host retains the component use until that original
promise settles. A retired mount cannot start a retry or discard the unresolved
command merely because its lifetime no longer admits work.

Runtime appends the prepared observation and its acknowledgement atomically. The annotation ledger stores opaque JSON, the exact provider, its release and the original references. Session trajectory export reads these annotations and execution evidence at one SQLite cutoff, including after the originating installation is withdrawn.
