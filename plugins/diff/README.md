# Workspace Diff

The changes page puts every changed file of a comparison on one page. It opens
on all uncommitted work and can show what is staged, what is not, or the whole
branch. Opening it for one file unfolds that file and brings it to the top.

## Review a change

- A file's header stays in view while its lines pass. From there the reader
  folds the file, opens it in the file reader or comments on all of it. Deleted
  files start folded. Jump to a file by any part of its name, old or new.
- **Viewed** records the exact patch and baseline for this Session, directory
  and comparison, and folds the file. A changed patch or baseline unfolds it.
- Comment on a line, a dragged range or a whole file. A range ends where the
  diff leaves lines out. Starting another comment keeps the one being written.
- Comments wait in the Composer as one reference, which follows their lines when
  they move. A comment whose lines changed stays with its file, keeps the code
  it was written about and says that it is outdated. Sending the message or
  removing the reference clears them.
- Copying the patch takes every text patch as Git writes it. The command says so
  when some files have none, such as binary or conflicted ones.

## Data and lifetime

The [reader](component/diffRead.ts) requests one `unified` comparison.
Each change supplies the paths, status and counts. The
[parser](component/visualDiff.ts) reads hunks for comments and keeps the
original patch for copying. A file type change has two Git headers and
one file in the review. An interrupted read keeps the last comparison.
Loss of access clears it for this workspace.

The page reads again when Runtime reports a change in the workspace. What
another application saved is read when the window regains focus. Refresh remains
available if observation fails.

[Comments](component/comments.ts) and [viewed files](component/viewedFiles.ts)
last for the component lifetime, as do folds and the reading position. They are
kept per Session and directory. The last comparison is kept per directory, so
coming back shows it at once, at the same place, while it is read again.

This package has no backend. [Build and select the release](../README.md#shared-page-resources)
to use changed component code. The [workspace integration tests](../../apps/web/tests/integration/runtime-http/workspace.e2e.test.ts)
exercise real Git comparisons through Runtime HTTP.
