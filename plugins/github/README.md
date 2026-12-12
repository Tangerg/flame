# GitHub connector

The optional `flame.github` backend reads GitHub.com issues, pull requests,
discussion, reviews, changed files, CI checks and UTF-8 repository files. It also
creates and edits issues, manages discussion and inline comments, creates PRs,
submits reviews and performs guarded direct merges. Typed operations and model Tools
enter the same use cases. GitHub owns the upstream business facts. This backend
owns original command admission, confirmed response receipts and read projections.
It requests background work from Runtime, which owns Run admission, execution
and accounting.

Build/install this package through the ordinary
[`first-party distribution`](../README.md). Its `github-operations` contribution
exports `flame.github.v1`; generated contracts and TypeScript bindings live in
`io.github.tangerg.flame/contracts`.

Open Pull request reviews from Project Home to manage the Project's saved
references. The GitHub plugin owns the links, their revision and their original
command receipts. Saving a reference does not access GitHub or enable follow-up
work. Opening a review uses the backend's existing access check.

Task Overview shows a saved pull request when its head repository, branch and
commit uniquely match the session checkout's configured upstream and local HEAD.
Expanding the row reads the base repository's check runs for that exact commit.

## Credentials and private data

Configure the optional secret input `token` through `plugins.configure` using the
installation's exact selected digest. Runtime's existing private installation
input store is the sole credential owner. It redacts inspection and delivers the
credential only as `GITHUB_TOKEN` to the selected executable. The backend retains
an immutable process-lifetime value and does not copy the token into its database,
query inputs, responses or portable package. Changing/clearing it uses the existing
quiescence and backend replacement lifecycle. Stdio release changes require entering
the credential again because the recipient executable changed.

An unset input permits unauthenticated public reads. A configured empty/invalid
token refuses backend startup; a rejected token returns `unauthorized`. Neither
path silently switches to public access. Fine-grained tokens need Issues read
permission for issue operations, Pull requests read for PR details/files/reviews,
Checks read for check runs/annotations, Commit statuses read for external CI and
Contents read for file reads in their selected repositories. See GitHub's
[authentication documentation](https://docs.github.com/en/rest/authentication/authenticating-to-the-rest-api).

Every write requires a configured token and the user's corresponding intent.
Fine-grained tokens require Issues write for issues, Issues or Pull requests write
for discussion comments, Pull requests write for PR creation/reviews/inline comments,
and Contents write for merging. GitHub enforces repository access, actor permissions,
branch protection and review restrictions. Enabling this installation does not grant
standing approval to its model tools; Runtime retains source-qualified tool policy.

`PLUGIN_DATA/github.db` retains original command inputs and value/refusal receipts,
plus conditional-response projections keyed by the exact API request/version and
credential fingerprint. It stores neither a credential nor another upstream issue
database. Every read contacts GitHub with current authority;
`304` uses only the captured body matching that request's ETag. Credential changes
cannot borrow another scope's cached response. Authentication, transport and storage
failures never return stale cached content. The cache retains at most 64 MiB of
response data/metadata, excluding SQLite overhead; eviction affects projections only.

## Pull request reviews

Open the installed **Pull request reviews** view and enter a repository and PR
number, such as `owner/repo#42`. Inspect the current revision to retain its base
and head commits. On a later inspection, findings from the preceding captured
revision stay available for recheck. Accept or defer an individual finding with
a reason on its inspected revision. Its code reference names the exact file,
commit, side and line. Revision links reopen the original base/head pair.

Choose **Follow new commits** to track this PR while the plugin is running. It
reconciles against GitHub once when following starts and every two minutes.
Each observed revision is saved before verification. A restart resumes pending
work at its captured head. A completed revision reuses its evidence when the
same base and head arrive again.

Verification fetches the captured base and head to a private detached worktree,
verifies the checkout SHA and checks the diff for whitespace errors. Prior
findings show their source revision and a bounded file diff. A person can
confirm, defer or resolve a finding on the selected revision with a reason.
The original finding and its earlier decisions remain accessible. Unresolved
findings carry forward when the next captured revision is checked. Private
repositories require GitHub Contents read permission.

### Project checks

Set the optional `review-checks` installation input to a JSON object keyed by
repository. The installed backend uses only these configured commands.

```json
{
  "owner/repo": {
    "environment": "macos-project-tools-2026-11",
    "checks": [
      { "name": "Tests", "command": "/bin/sh scripts/check.sh", "timeoutSeconds": 90 }
    ]
  }
}
```

The environment name identifies the toolchain and dependencies prepared by the
installation owner. Update it when that environment changes. A policy can name
one to four checks and optional absolute `readOnlyPaths` for prepared tools or
dependencies. Use absolute tool paths or set the command's PATH when it needs
tools outside the system PATH. Each command has a 1 to 300 second deadline.

On macOS each check runs offline in a fresh restricted copy of the checked-out
tree with a clean environment. The worktree and its verification copies are
removed after the attempt. Each result records the SHA through its enclosing
review, the command, declared environment and policy digest, runner, elapsed
time, exit status and bounded output. Unsupported runners and changed or removed
policies report checks as unavailable. After a restart an unfinished revision
can rerun its checks in fresh copies of the same commit.

### GitHub App delivery

Set the optional `webhook-port` and secret `webhook-secret` installation inputs
together. The selected backend listens only on `127.0.0.1`. Configure the GitHub
App to send JSON pull request events to a trusted HTTPS endpoint forwarding
`POST /github/review-webhook` to the local listener. Preserve the request body
and GitHub signature headers and use the same signing secret in the App. The
receiver verifies the raw-body HMAC before interpreting the event. See GitHub's
[validation guide](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries).

A signed `pull_request.synchronize` event for a followed PR durably captures the
exact base and head before acknowledging it. Duplicate captures and events for
other PRs are ignored. A delayed delivery can add a historical revision while
the current publication target still comes from a fresh GitHub read. The
background worker rechecks current PR access before verification. Polling
continues to reconcile the current head when the listener is disabled or an
event is missed. Intermediate heads are available when those commits reach
Flame by delivery or polling.

Checking a retained revision records CI only for its head SHA. Discussion
comments captured from the pull request retain their upstream identities and
revision times. Repeated observations of one comment version reuse its captured
entry. Use **Continue from this comment** to attach it to the current Composer.
The review inspector reads the first 32 comments and check runs at a time.
The plugin reports incomplete check coverage if GitHub offers another page or
returns a different SHA.

`review-work.v1` checks current access to the pull request before serving stored
review work. `update-review-work.v1` uses the expected work version for a new
inspection, finding or individual human decision. The local decision and
command receipt commit together. **Publish comment to GitHub** submits a separate
review at the selected head through the original GitHub write and receipt
protocol. Publishing checks GitHub's current head before sending the review and
rejects a stale draft. The GitHub API takes the captured commit SHA without a
conditional head check, so a head change during submission can still leave a
review on that captured commit. Reopening an original command recovers its
receipt even when the head has advanced. The review workspace stores its data in
the same account-scoped GitHub database.

## Issue delivery

Set the optional `issue-delivery` installation input to enable one repository
for one Flame project. Use the project ID shown under **Project background**.
The GitHub credential needs repository metadata, contents, and checks read
access and permission to comment on issues. Configure project checks under
`review-checks` for the same repository.

```json
{
  "repository": "owner/repo",
  "projectId": "prj_example",
  "branch": "main",
  "label": "flame-delivery",
  "provider": "anthropic",
  "model": "your-configured-model"
}
```

For immediate delivery, subscribe the GitHub App to Issue events at the same
signed webhook endpoint. Open, labeled, and reopened Issues are eligible when
they carry the configured label. Reconciliation also walks the repository’s
open, labeled Issues and recovers missed events. An Issue has one delivery
identity per project and repository, including after duplicate deliveries or a
restart. Rotating the installation token preserves the original Run, evidence and
publication receipt. Reads and publication check the current credential's access
to the original repository and Issue. Team invitations remain bound to the
credential and verification policy that issued them.

Open **Issue deliveries** from Project Home to see the queue before
the first Run starts. Issue Runs share the project’s pause and admission limits.
Each Run uses its own retained, detached worktree and can read and search that
commit. Project checks run in the configured offline sandbox. The report needs
passing local checks and a complete, passing GitHub check list for the same SHA.
When a refresh finds that the upstream branch moved on, the delivery keeps the
original report and SHA for inspection and stops offering approval.

The approval button shows exactly which comment will be posted to the original
Issue. Flame records the approval against the report and checks access, the
Issue, the evidence and the branch head again before posting. GitHub Issue
comments carry the verified SHA in the body. An acknowledged post retains the
original GitHub comment receipt. If GitHub could have accepted a write but its
response was lost, the delivery remains unconfirmed and the original command
does not post a second comment. Closing the Issue, removing its label or losing
repository access blocks a new post and hides the delivery from new reads.
If an access or evidence check refuses a Runtime approval command, retrying its
key through the original binding returns the recorded reason. Once the checks
pass, a fresh approval can use a new key. The verification progress and
receipts stay with the delivery.
When GitHub restores eligibility, the same delivery becomes visible again.
Changes to verification settings preserve visible reports and receipts.
Further verification and new publication require the delivery's captured policy.
Signed Issue events and periodic reconciliation refresh that view.

## Writes and original outcomes

Use the same `github-operations` contribution, installation target and complete
generated contract. Human commands carry an idempotency key. Model tools obtain
their logical identity from Runtime metadata; arguments cannot select another key.

| Typed method                                  | Model Tool                    | Operation                                                                                            |
| --------------------------------------------- | ----------------------------- | ---------------------------------------------------------------------------------------------------- |
| `flame.github/create-issue.v1`                | `create_issue`                | Create an issue with title, optional body, labels and assignees.                                     |
| `flame.github/update-issue.v1`                | `update_issue`                | Patch supplied title/body/state/reason/labels/assignees.                                             |
| `flame.github/create-issue-comment.v1`        | `create_issue_comment`        | Add discussion to an issue or PR.                                                                    |
| `flame.github/update-issue-comment.v1`        | `update_issue_comment`        | Replace an inspected discussion comment's body.                                                      |
| `flame.github/delete-issue-comment.v1`        | `delete_issue_comment`        | Delete an inspected discussion comment.                                                              |
| `flame.github/create-pull-request.v1`         | `create_pull_request`         | Create a PR from existing branches, optionally as a draft or from a fork.                            |
| `flame.github/submit-pull-request-review.v1`  | `submit_pull_request_review`  | Create and submit an explicit review event at the inspected commit, optionally with inline comments. |
| `flame.github/merge-pull-request.v1`          | `merge_pull_request`          | Direct merge with the inspected head SHA and explicit merge method.                                  |
| `flame.github/create-pull-request-comment.v1` | `create_pull_request_comment` | Add an inline code-review comment at an inspected commit/path/line/side.                             |
| `flame.github/reply-pull-request-comment.v1`  | `reply_pull_request_comment`  | Reply to a top-level inline comment in its existing thread.                                          |
| `flame.github/update-pull-request-comment.v1` | `update_pull_request_comment` | Replace an inspected inline comment's body.                                                          |
| `flame.github/delete-pull-request-comment.v1` | `delete_pull_request_comment` | Delete an inspected inline comment.                                                                  |

Input preserves authored text. Empty update body clears it; empty `labels` or
`assignees` arrays clear those sets. Omission preserves the corresponding upstream
field. Metadata arrays are replacement sets, so inspect current issue metadata
before editing them. GitHub has no atomic revision condition for issue/comment
edits; the plugin does not invent a local revision or claim that a prior read locks
the resource. Responses expose GitHub's actual issue ID, metadata and state reason,
including label/assignee changes GitHub can ignore when the actor lacks push access.
Closing as a duplicate requires `duplicateIssueId`, the canonical issue's global
`id` returned by `get_issue`, rather than its repository-local `number`.

Review submission requires an explicit `commitId` and `APPROVE`, `REQUEST_CHANGES`
or `COMMENT` event. The latter two require a body. The single GitHub request creates
and submits that review; no pending review or local review state machine is created.
Creating one inline comment takes a named `comment` object containing its path,
body and location. The same inline-comment type owns each entry in a submitted
review's `comments`. Ranges use `line`/`side` and paired `startLine`/`startSide`; the plugin does not
translate outdated lines to a new head. PR creation never pushes or creates commits.

Merge requires `headSha` and `mergeMethod` (`merge`, `squash`, `rebase`). GitHub checks
that SHA while merging; a changed head returns `conflict`, and a blocked merge
returns `not_allowed` or `forbidden`. A successful result requires GitHub's explicit
merged flag and merge commit SHA. Merge queues and stacked PRs require GitHub's
separate asynchronous API; this direct operation does not implement or emulate it.
Successful merge results contain the merge SHA and message; successful deletions
contain the deleted comment ID. The typed success result owns that conclusion,
without an independently writable `merged` or `deleted` flag.

Before any remote write, one short private transaction retains the exact original
JSON and command identity and invalidates cached read projections. Only the first
admission may perform HTTP I/O. No SQLite transaction spans that I/O. The confirmed
GitHub response or known refusal then commits as the original receipt. Recovery
reads that receipt without contacting GitHub or rerunning the operation, including
after backend restart, later edits or deletion. Changed method/input under the same
key returns `command_conflict`. Human and model receipts project this same record.

Transport loss, cancellation, 5xx, redirects, malformed/oversized success bodies
and local settlement failure leave the outcome unconfirmed. GitHub may already
have changed the resource. No retry, current-resource comparison, matching-comment
search or synthetic GitHub idempotency key can establish the original command's
outcome. An absent receipt never authorizes another attempt. Explicitly retiring
Runtime's retained command abandons recovery; it does not cancel or undo upstream
work. Known argument, credential, permission, rate-limit and validation refusals
remain immutable results of that original command.

Titles are bounded to 256 Unicode code points, comment/body text to 65,536 and each
encoded outbound write to one MiB. Success acknowledgements remain bounded by the
same four-MiB response policy as reads. Credentials and raw GitHub error bodies are
not copied into errors or receipts.

## Queries

Use generic `plugins.call` / `plugins call --request ...` with the contribution's
installation, release, contract and an installation target. Queries have no command
key or mutation receipt.

List queries default to page 1 and 32 results. Issues and pull requests
default to open items. Use the returned next page with the same filters
and page size to continue. An absent next page ends the list.

| Typed method                                 | Model Tool                   | Input                                                                               |
| -------------------------------------------- | ---------------------------- | ----------------------------------------------------------------------------------- |
| `flame.github/list-issues.v1`                | `list_issues`                | `repository`, `state` (`open`, `closed`, `all`), `page` (positive), `limit` (1–100) |
| `flame.github/get-issue.v1`                  | `get_issue`                  | `repository`, positive issue `number`                                               |
| `flame.github/read-file.v1`                  | `read_file`                  | `repository`, relative `path`, optional nonempty `ref`                              |
| `flame.github/list-pull-requests.v1`         | `list_pull_requests`         | Issue-list inputs, optional `base` branch and `head` (`owner:branch`)               |
| `flame.github/get-pull-request.v1`           | `get_pull_request`           | `repository`, PR `number`                                                           |
| `flame.github/list-pull-request-files.v1`    | `list_pull_request_files`    | `repository`, PR `number`, `page`, `limit`                                          |
| `flame.github/list-issue-comments.v1`        | `list_issue_comments`        | `repository`, issue/PR `number`, `page`, `limit`                                    |
| `flame.github/list-pull-request-reviews.v1`  | `list_pull_request_reviews`  | `repository`, PR `number`, `page`, `limit`                                          |
| `flame.github/list-pull-request-comments.v1` | `list_pull_request_comments` | `repository`, PR `number`, `page`, `limit`                                          |
| `flame.github/list-check-runs.v1`            | `list_check_runs`            | `repository`, commit `ref`, `page`, `limit`                                         |
| `flame.github/list-check-annotations.v1`     | `list_check_annotations`     | `repository`, `checkRunId`, `page`, `limit`                                         |
| `flame.github/list-commit-statuses.v1`       | `list_commit_statuses`       | `repository`, commit `ref`, `page`, `limit`                                         |

PR details retain the head/base SHA, draft flag, merge timestamp, mergeability and
change counts. Missing `mergeable` means GitHub has not computed an answer; it is
not a conflict verdict. A deleted fork can have no head repository. Discussion
comments, review decisions and inline comments remain distinct upstream resources.
Inline comments retain the original commit/line and reply parent; a missing current
line does not move an outdated comment onto the latest diff.

Changed files retain renames and optional patches. An absent patch does not mean
an empty diff. GitHub exposes at most 3000 PR files; `limitReached` marks this
ceiling and ends the exposed continuation without claiming completeness. Pages
are live upstream reads, not a frozen PR snapshot. Read exact head/base file
contents and checks using the SHAs from the inspected PR when revision matters.

Check runs use GitHub's `latest` filter, expose unfinished status and nullable
conclusions, and retain original diagnostic text and annotation counts. The
annotation query supplies line diagnostics using the returned check run ID.
GitHub limits ref-based checks to the most recent 1000 check suites. Commit
statuses separately cover external CI and preserve upstream reverse chronological
history; an older successful status does not supersede a newer pending/failing one.
Empty check/status pages do not establish that branch protection requirements pass.

`repository` is `owner/name`. Issues include a `pullRequest` discriminator because
GitHub's issue endpoints also return pull requests. Listing projects the next page
number from GitHub's Link header; later requests stay bound to the caller's
repository and filters. No link, redirect or download URL can choose an HTTP target.
Files preserve their returned path, SHA, URL and UTF-8 text. Directories, other
resource kinds, binary content and unsupported encodings are explicit refusals.
The local file ceiling is one MiB; a representation unavailable from GitHub's
Contents API is refused rather than fetched from another endpoint.

The client uses REST API `2026-03-10`, a 30-second request deadline, four MiB
response admission and a fixed HTTPS API origin. It refuses redirects and does not
retry HTTP error responses. Rate limits, forbidden/not-found resources and invalid
queries remain explicit failures. Malformed upstream data stays a protocol failure;
it cannot become an empty successful page.

GitHub's [issues](https://docs.github.com/en/rest/issues/issues?apiVersion=2026-03-10),
[pull requests](https://docs.github.com/en/rest/pulls/pulls?apiVersion=2026-03-10),
[reviews](https://docs.github.com/en/rest/pulls/reviews?apiVersion=2026-03-10),
[review comments](https://docs.github.com/en/rest/pulls/comments?apiVersion=2026-03-10),
[checks](https://docs.github.com/en/rest/checks/runs?apiVersion=2026-03-10),
[commit statuses](https://docs.github.com/en/rest/commits/statuses?apiVersion=2026-03-10),
[contents](https://docs.github.com/en/rest/repos/contents?apiVersion=2026-03-10) and
[conditional request](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api#use-conditional-requests)
contracts define the external boundary. Enterprise endpoints, OAuth flows,
asynchronous merge queues and context contribution require their own demonstrated needs.

Generate with `make generate` and verify the
changed backend with `go test ./plugins/github/backend/... -count=1` from
the repository workspace. Tests use deterministic HTTP transports and no live
GitHub credentials.

## Contract publication

The plugin's `contractgen/` program owns its Portable definition. `make generate`
from the repository root refreshes `contracts/contract.generated.go` before the
package and client projections. Handwritten DTOs and schema hooks in
`internal/wire` remain independent of that generated descriptor. The backend and
exported author implementation bind the published contract with `plugincontract.BindMethod`;
an author's local `go generate` refreshes projections without redefining identity
from relocated Go types.

## Team access and work intake

Open **Team and work intake** from Project Home. A grant covers a
specific original Issue delivery in the configured Project. The member name is
retained in the access audit. GitHub's current eligibility is checked before a
new grant and receipt are committed. The owner can grant task access, add verification
access on the original Runtime, and select Viewer, Reviewer, or Publisher.
Reviewers with machine access can read the publication draft. A Publisher with
both access grants can approve and publish the exact report from a mobile
browser. The publication uses the original evidence gates and stores the original
receipt on the Issue delivery.

Set `team-origin` to the HTTPS origin that routes `/flame/team` to the GitHub
plugin's existing loopback `webhook-port`. Set `team-secret` to a private signing
secret of at least 32 characters. The plugin accepts a loopback HTTP origin for
local testing. The Team panel shows a private invitation after granting access.
Invitations expire after seven days. Revocation invalidates the invitation for
the task, verification evidence and approval. Signer and revocation events remain
in the Project audit. Invite credentials travel in the URL fragment and the
browser holds them while the page is open.

For work intake, configure `work-intake` with a `projectId` and one or both
source scopes. Provide `linearOrganization` and `linearTeam` with
`linear-secret` for Linear Issue creation. Provide `slackTeam`, `slackChannel`
and the workspace's HTTPS `slackOrigin` with `slack-secret` for Slack
`app_mention` events. Route `/flame/intake/linear` and `/flame/intake/slack`
through HTTPS to the same loopback listener. Each signed event is retained once
for its Project. Open its link in the Team panel to return to the original
issue or message.

Signing follows the [Linear webhook protocol](https://linear.app/developers/webhooks)
and [Slack request verification](https://docs.slack.dev/authentication/verifying-requests-from-slack/).
