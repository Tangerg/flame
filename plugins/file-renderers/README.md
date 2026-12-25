# File renderers

An optional first-party Markdown component for complete Runtime file reads. Install
this directory and enable it through the local application. It declares `md`,
`markdown` and `mdx` extension selectors with file scope and `fileRenderer` placement.
Equally ranked matches remain ambiguous and retain the source view.

Runtime owns file access. The client supplies `context.file`, a frozen projection of
one accepted read: workspace, requested path, content, start line, total lines and
truncation. The component does not read another file or follow current navigation.
Partial and truncated reads use the existing source view before loading the module;
line navigation starts in source mode. Loading, render failure, connection retirement
and disablement preserve the recorded source.

The preview is the shared [`Markdown`](../../packages/ui/README.md#panels-and-reading)
component. HTML is laid out within the limits of GitHub, since that is what such files
are written for. In MDX it stays text, because its tags are components. Front matter is
shown as YAML. Links to the web open in the browser, links within the file move to
their place, and a path to another file is named beside its label. Images are links to
where they can be seen, never loaded ones.

Every block names the lines of the file it came from, so a quotation from the preview
cites the source. The host file header owns file identity, range metadata, Source mode
and navigation.

The release build compiles the namespace-local `components/component.js`. The three
extension declarations share that module and export.
The exact-release component Use and client generation are the same as other installed
components. Code replacement may require a window reload; logical disposal does not
claim JavaScript module unloading. Appearance remains owned by shared UI and the client.
