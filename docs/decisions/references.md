# References

A reference pins something the user pointed at, such as lines of a file, a quoted
reply or a slide element, so the Agent works on exactly that and not on whatever a
view shows later.

## Owners

The producer of a reference owns what it points at. A host reader or an installed
component writes the reference when the user adds it: a one-line `label` people
see and the `text` the model receives, naming the exact object, version and
position. A slide reference names the saved revision; a file reference carries
the lines the user saw.

The Composer owns an unsent reference. The user can open it to read exactly what
the model will receive and remove it; nothing edits it, because only its producer
knows what it means. Adding the same reference twice keeps one. Drafts persist
references with their text, and editing or resending a message brings its
references back.

Runtime owns a sent reference. It is a `reference` content block of the user
message, stored and exported as sent, refused anywhere but user input, and
rendered for the model between a frame that names its label, so the model can
tell what the user pointed at from what the user wrote.

## Returning to sources

The Deliverables producer includes a view link in the reference text. The link
names the saved revision and position. Flame opens that target through the
original installed view, and copying the reference retains the link. Runtime
continues to store the text as sent.

Other readers need a domain to resolve their targets and report when a source
has changed or been deleted. Local diff lines need a comparison-pinned source.
