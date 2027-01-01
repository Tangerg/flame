# Documents

`flame.deliverables` stores editable Office documents and imported PDFs on the
Runtime host. Open **Documents** to create or import a file. Choose a
revision to edit it, review changes, hand a selection to the Agent or export it.

## Working with revisions

- Each revision retains its native bytes. Editing requires the expected head
  and creates a revision. If the head moves, inspect the conflicts before
  applying your draft.
- Open **Revision history** to read earlier versions. For Office files,
  **Changes** can compare the open version with an earlier one from any
  history page you have loaded. Search by date, operation or revision ID.
  A short ID distinguishes matching operations in the same second.
- On an earlier version, open the menu and choose **Restore this version**.
  Check the version before confirming. Restoring creates a new version
  and keeps intervening history. To branch, make a copy instead.
- Draft controls stay below the document as you scroll. **Compare** lets
  you choose which version to keep for each conflicting edit and confirm
  any changes that lost their targets. With local storage available, those
  choices stay with this draft on this device until the draft or the version
  being compared changes. **Update draft** moves the selected edits to the
  current version. **Save** then creates a revision. **Discard draft** asks
  for confirmation before removing the draft and its undo history.
- The list identifies documents with unfinished edits, comments or reviews.
  If drafts or suggestion choices cannot be stored on the device, they stay
  in the open Documents panel. Free some space and choose **Retry** before
  closing the panel. Opening a second window leaves stored drafts intact.
  If another window changed a draft while storage was unavailable, keep a
  copy of your temporary edits before closing. The stored draft is preserved.
- Hand off a specific revision and selection. Review suggestions against
  the original revision and select the edits to keep. **Add to draft** records
  your decision and stages the selection as one undo step after confirmation.
  Save the draft to create a revision. You can add an accepted suggestion
  again from its history if you undo or lose the draft. The history links
  to the saved comparison for the edits you kept unchanged.
- Comment on the whole document or an Office selection. A draft keeps the
  revision and selection where you started typing. Moving the selection leaves
  the draft in place until you choose **Move to selection**. Comments and
  replies in progress stay on this device when local storage is available.
  Resolving a discussion leaves its replies under **All**. A new reply keeps
  it resolved until someone explicitly reopens it.
- A Session can offer a document for review while its current revision
  comes from a successful Tool call in that Session. Each revision records
  its author's invocation. The list exposes `headCall` for model revisions
  so the review panel can locate the original result without downloading
  earlier revisions. A human edit replaces the head and clears the offer.
- Creation and import capture the Project from the Run or active Session.
  Project lists filter discovery. A known document ID can still be opened
  directly. Archiving a Project leaves its documents intact.
- **Copy research reference** identifies the project document and its open
  revision. For a PDF, choose a preview first to include that rendering. In
  Project research, a page of the imported material leads to the same preview.
- When you send a selection or a comment to the composer, hover over its
  reference or press Down Arrow to read it. **Reference details** shows the
  request and the exact revision. Press Escape to close the preview and
  Enter on the reference to reopen the source. A spreadsheet reference shows
  up to 200 cells in row order and links to the entire range.
- Opening a document shows its latest preview. A link to an earlier preview
  takes you there directly. Select the pages covered by one verdict and enter your notes.
  Open **Page overview** to jump to a page. A check marks a page reviewed
  by a person. An underline marks a page in the current draft. A page can
  have both marks. Each preview keeps its own local draft.
  **Next to review** skips selected pages and pages already reviewed by
  a person in this preview. A model
  review leaves the page open for human review. **Past reviews** opens the
  original preview at the first page named in a review. Recording a review
  leaves publication decisions separate.
- In **Preview and checks**, select a cell address to go to its formula in
  the workbook or a page number to inspect the corresponding preview.
  **View original results** keeps each diagnostic with its code and location.
- In a workbook, open the address beside the sheet names. Enter a cell such as
  `B63`, a range such as `A2:C4`, or an address on another sheet such as
  `'Q1 revenue'!$B$3`. Press Enter to select it or Escape to keep your place.
  A link to the selection opens the whole range. A reference in a message
  also keeps the revision from which you selected the cells.
- In a presentation, use the arrows beside the title to change slides.
  Open the list to jump by number or title. The element selector also
  includes objects without a position on the canvas. Choose **Whole slide**
  to work with the slide itself. Select a positioned object and press
  Shift+Tab to focus it on the canvas. Move it with the arrow keys.
  Escape cancels an unfinished edit or drag before it clears the selection.
- A rendered page, formula result, check or review belongs to one revision and
  source hash. Render again after editing. Saving a file alone records neither
  visual review nor delivery to another person.

## Supported files

| Format | Create or import                                                 | Typical changes                                                      |
| ------ | ---------------------------------------------------------------- | -------------------------------------------------------------------- |
| DOCX   | Styled paragraphs, lists, tables, images and references          | Replace exact runs, insert paragraphs, restyle or remove blocks      |
| XLSX   | Typed values, formulas, styles, tables and charts                | Set cells, recalculate, export a sheet as CSV                        |
| PPTX   | Editable text, shapes, tables, images, charts, notes and masters | Move objects, update chart data, insert, duplicate or reorder slides |
| PDF    | Import passive classic-xref files or render Office documents     | Rotate or reorder pages and fill supported AcroForm fields           |

The [native format handlers](backend/formats) preserve untouched parts on
supported edits. Admission rejects unsafe relationships, active content and
oversized packages. Encrypted or signed PDFs, object streams and attachments
are unsupported. Worksheet names are limited to 31 UTF-16 code units.
Check the [content contract](contracts/content.ts) for exact operations.

## Agent workflow

1. Call `deliverables_read_catalog` for a format and section. For example,
   `{"format":"docx","section":"example"}` returns a creation example. Pass
   the create object directly as `content`.
2. Use `deliverables_read` for the revision and asset IDs. Page through
   `deliverables_read_blocks`, `deliverables_read_sheets` or
   `deliverables_read_slides` for original object IDs and values. Follow
   continuation and truncation information before drawing conclusions.
3. Read the `edit` schema and supply the exact expected values in `operations`.
   An edit applies together. Use `deliverables_suggest` to request review first.
4. Recalculate formulas when needed. LibreOffice writes a new XLSX revision.
   Check missing caches and formula errors. Values supplied by a model cannot
   establish calculated results.
5. Render the final revision. Read `deliverables_read_assessment` and inspect
   the real page images with `deliverables_view_page`. Office renderers can
   differ. A successful conversion alone cannot establish layout quality.

For scanned PDFs, configure text extraction and English OCR. Check extracted
text against the page image before citing it. In a Project, copy a retained
render's research reference to [Knowledge base](../knowledgebase/README.md).
It identifies the exact revision, render and original page evidence.

## Runtime host setup

The managed Node backend bundles its dependencies. Configure absolute paths
through installation inputs. The `engines` catalog section reports availability.

| Task                                                 | Prerequisites                                        |
| ---------------------------------------------------- | ---------------------------------------------------- |
| Create, import, inspect, edit or export native bytes | Supported OS confinement                             |
| Recalculate a workbook                               | LibreOffice                                          |
| Render Office files                                  | LibreOffice and Poppler `pdfinfo` and `pdftoppm`     |
| Render a PDF                                         | Poppler `pdfinfo` and `pdftoppm`                     |
| Extract text and recognize scans                     | Poppler `pdftotext`, Tesseract and `eng.traineddata` |

| Installation input         | Backend projection              | Value                                                                                        |
| -------------------------- | ------------------------------- | -------------------------------------------------------------------------------------------- |
| `office-executable`        | `FLAME_DELIVERABLES_OFFICE`     | Absolute staged `dsoffice` path on macOS; distribution LibreOffice entry point on Linux      |
| `pdfinfo-executable`       | `FLAME_DELIVERABLES_PDFINFO`    | Absolute Poppler `pdfinfo` path                                                              |
| `pdftoppm-executable`      | `FLAME_DELIVERABLES_PDFTOPPM`   | Absolute Poppler `pdftoppm` path                                                             |
| `pdftotext-executable`     | `FLAME_DELIVERABLES_PDFTOTEXT`  | Absolute Poppler `pdftotext` path; optional text extraction                                  |
| `tesseract-executable`     | `FLAME_DELIVERABLES_TESSERACT`  | Absolute Tesseract executable for PDF scan recognition                                       |
| `tesseract-data-directory` | `FLAME_DELIVERABLES_TESSDATA`   | Absolute admitted directory containing `eng.traineddata`                                     |
| `tool-installation-roots`  | `FLAME_DELIVERABLES_TOOL_ROOTS` | JSON array of specific read-only installation directories when system roots are insufficient |

Each operation verifies the executables it uses. PDF previews do not require
Office, and workbook recalculation does not require Poppler. Tesseract and its
trained data are checked when a PDF page needs OCR. All configured read roots
are checked on every operation because every child can read those directories.
A deadline during execution identifies the stalled tool in the refusal.

Poppler renders ranges of pages. Each range fits the remaining output budget
even at the per-file limit. Rendering may outlive a single Runtime reply.
Follow the admitted command with `commands.get` under its original key
until it settles.

Only admit specific read-only installation roots. Broad home, workspace and
filesystem roots and overlaps with plugin data are refused. Provide fonts
through the admitted installation. The private Office profile disables macros
and external link updates.

- **Linux** requires bubblewrap, `/usr/bin/prlimit`, a private PID namespace
  and a read-only procfs mount inside it. Host policy must allow these
  namespaces. Use the distribution's `libreoffice` wrapper. Debian-family
  packages also need read access to `/etc/libreoffice`.
- **macOS** requires Seatbelt and the verified native Office worker below.
  An incompatible inherited profile blocks execution. Resident memory is
  sampled, so the limit can briefly be exceeded.
- **Windows** has no supported format processing backend.

[Confinement](backend/confinement.ts) applies to native parsing and rendering.
Missing isolation refuses the operation. [Resource limits](contracts/limits.ts)
bound memory, execution, queued work and outputs. An unconfirmed process exit
retains scratch data and blocks reuse of the worker.

### macOS Office installation

From this directory, stage the pinned worker in an absolute directory.

```sh
node scripts/office-toolchain.mjs --output /absolute/toolchains
```

Set `office-executable` to the printed `dsoffice` path. Add its package directory
(the parent of `bin`) to `tool-installation-roots`. For Poppler add Homebrew's
`Cellar` and `opt`, or `/opt/local` for MacPorts. Use MacPorts for Intel macOS.
The desktop `soffice` launcher requires services outside the worker's profile.

The [release pins](backend/office-release.json) authenticate the archive and
its `prebuilds.json` manifest for `arm64` and `x64`. That manifest supplies the
engine version, paths and file digests. Staging verifies every listed file
before publishing or reusing an installation. The backend rechecks the
manifest and worker before use.

Use `--arch` to select a package and `--offline` to use the prepared cache.
Keep the notices, licenses and corresponding source with the installation.
Replace a damaged installation as a unit while the backend is quiescent.
Activation never downloads or repairs tools.

## Export and recovery

Uploads check offsets, total bytes and SHA-256. An import that was interrupted
goes on where it stopped once the same file is chosen again, and an upload that
nobody finished makes room for the next ones. Export the native file, an Office
preview as PDF, a worksheet as CSV or a ZIP with the source, preview and evidence
manifest. The export dialog uses the preview being viewed. For Office PDF and
ZIP exports, `renderId` must belong to the selected revision and identify a render.
Omitting it selects the latest render. The ZIP's `evidence.json` lists all
assessments and identifies the included preview in `includedRenderId` (null if
there is none). A PDF source is always exported unchanged as PDF. A browser
download request, a confirmed native save and user cancellation are distinct
results of `WorkbenchContext.saveFile`.

The [archive](backend/archive.ts) in `PLUGIN_DATA/deliverables.db` commits a
change together with the receipt of its command. A command that failed, was
canceled or was interrupted changed nothing, and repeating one returns its
original answer. Files are stored and downloaded in parts. A
[full archive](contracts/limits.ts) refuses changes until documents are
removed. A release with another format refuses the archive at start, and
`plugins.log` names the file. Keep it with its release and start with a new one,
as the [data policy](../../DEVELOPMENT.md#pre-release-data-policy) says.

## Development

See [package builds](../README.md#build-a-distribution) and the
[Research Artifact contract](../../sdk/go/plugin/researchartifact).
A `flame.research-artifact/read.v2` query checks exact revisions in one
Project and returns one result per selection in request order. A missing or
out-of-Project revision occupies its own position with `available` set to
`false`.
The [model tools](backend/model.ts) project the [typed methods](contracts/methods.ts).
Bundled licenses are in [third-party notices](package/THIRD_PARTY_NOTICES.txt).

Run `npm run check --workspace @flame/plugins` from the repository root.
For host qualification, configure the inputs above and run with
`FLAME_DELIVERABLES_NATIVE_TESTS=1` for Office and
`FLAME_DELIVERABLES_OCR_TESTS=1` for mixed PDFs. Verify the native save panel
on macOS.
