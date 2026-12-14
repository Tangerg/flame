# Workspace Diff

Open the changes summary to review the working tree. Switch to the branch
comparison to review committed work as well. Opening a specific file starts
with a working-tree read scoped to that path. **Files** returns to the
workspace overview for the selected comparison.

## Review a change

- Filter by path or show only files that still need review. A rename matches
  both names. Previous and Next step through the filtered list.
- **Viewed** records the exact patch and baseline for this Session, directory
  and comparison. A changed patch or baseline puts the file back on the list.
  The open reader keeps its position when the same version returns.
- Copy a file's entire text patch from its reader. The overview copies complete
  text patches and indicates when the result is partial. Binary markers cannot
  reproduce file contents. Non-UTF-8 patches retain their manifest entries.
- Add feedback from the gutter or toolbar. Choose the before or after side and
  a continuous range of displayed lines. Use separate notes for changes divided
  by omitted lines. The note keeps its original location and excerpt.
- Before attaching feedback, the component reads each comparison again and
  flags stale locations. You can still attach the original notes after seeing
  the warning. The Composer owns the draft and its eventual delivery.

## Data and lifetime

The [reader](component/diffRead.ts) requests `workspace.diff.get` with
`format: "visual"`. Runtime captures the Git baseline, bounded patch and
manifest together. The [parser](component/visualDiff.ts) checks the rendered
files and rename paths against the manifest. Counts and statuses come from
that same response. A failed refresh retains the last accepted comparison.
Partial, pending and failed reads cannot establish review completion.

[Review feedback](component/reviewFeedback.ts) and [viewed files](component/viewedFiles.ts)
use the same version check. A visible reader subscribes to workspace changes
before reading. Refresh remains available if observation fails. Navigation
retains local review state for the component lifetime.

This package has no backend. [Build and select the release](../README.md#shared-page-resources)
to use changed component code. The [workspace integration tests](../../apps/web/tests/integration/runtime-http/workspace.e2e.test.ts)
exercise real Git comparisons through Runtime HTTP.
