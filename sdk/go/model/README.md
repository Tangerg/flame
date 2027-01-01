# Model selection

This public value owns the provider/model/reasoning identity shared by Runtime and
independent feature authors. Construct it with `New` or `NewWithReasoningEffort`.
The zero value requests the owning use case's default; a configured value names
provider and model together. Provider inference is not supported. `ValidateExact`
requires a configured identity when the calling operation needs one.

`Patch` changes that identity atomically. Provider and model must be supplied
together. Changing the pair without an explicit effort resets reasoning to the
new model's provider default; an effort-only edit retains the current pair.

JSON and generated schema share the closed `provider`, `model`, `reasoningEffort`
field set. All three strings are required, including empty strings for default
selection. Failed decoding does not mutate a previous value. The public plugin
model-selection policy transports its own explicit query projection; Runtime
still admits the chosen identity before provider construction.

`Use` names whose work a call does: `interaction` is the conversation, `utility`
is background work on the model the user chose for it, and `independent` is a
plugin's own work on a model it names. It informs routing. Capacity admission and
pricing retain their core owners.

Runtime's model adapter admits choices against the released Scope model
catalog. Host role configuration, physical endpoint evidence and
execution token-limit policy retain their existing owners.

`ReplaceResultMedia` and `DescribeMedia` put text in place of the media in Tool
results that a model or its API does not read. Runtime and the provider adapters
share them, so a model reads the same words from both.
