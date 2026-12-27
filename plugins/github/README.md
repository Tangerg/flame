# GitHub connector

`flame.github` reads GitHub.com issues, pull requests, discussions, CI and
UTF-8 files. It can also write issues, comments, reviews and pull requests
and request a direct merge. GitHub owns repository state. The installed
backend stores local review work and the original outcomes of commands.

[Build the package](../README.md#build-a-distribution) and select the
`github-operations` contribution. See the [generated operations](package/io.github.tangerg.flame/contracts/API_REFERENCE.md)
and [wire schema](package/io.github.tangerg.flame/contracts/schema.json) for
the supported queries, commands and inputs.

## Credentials and private data

Use `plugins.configure` with the selected release digest to set the optional
secret `token`. Runtime delivers it as `GITHUB_TOKEN` to that executable.
Changing it requires a quiescent backend. Re-authorize a new executable.
Omitting the token permits public reads. Invalid credentials fail explicitly.

Grant only the repository access required by the intended work. Reads can
require Issues, Pull requests, Checks, Commit statuses or Contents access.
Writes require the corresponding permission and the user's intent. Merging
requires Contents write access. Repository protections still apply. See
[GitHub authentication](https://docs.github.com/en/rest/authentication/authenticating-to-the-rest-api).

`PLUGIN_DATA/github.db` retains command evidence, review work and conditional
read results. Each read uses current authority. A `304` reuses only the
matching response for the original request and credential fingerprint.
An access or transport error cannot serve a cached body.

## Pull request reviews

1. Open **Pull request reviews** from Project Home and add a pull request by
   its reference, such as `owner/repo#42`, or its address on GitHub. This only
   saves the link. **Start review** retains the base and head commits, the
   checks and the discussion as a version of the review.
2. **Changes** shows the files of the newest version. Press **+** beside a line
   to record a finding on it. **Overview** also takes one by its path and line.
   With local storage available, each version keeps one unfinished inline finding
   on this device for this project. Open its draft in **Overview** to continue.
   If newer commits have arrived, finish the draft on its original version in
   **Overview**. Cancel discards it. A confirmed save clears only the submitted
   draft, so edits made while an answer is missing survive recovery.
   Give a reason to accept, defer or resolve a finding. A new version carries
   unresolved findings forward for recheck. Earlier decisions remain available
   at their original version.
3. Turn on **Follow new commits** to reconcile on activation and every two
   minutes while running. Verification checks the captured SHA in a private
   detached worktree. Pending work resumes at that SHA after restart.
4. **Checks** lists the project's checks together with the check runs and commit
   statuses on GitHub, problems first. Unfinished checks and further pages on
   GitHub are named. Empty results cannot prove branch protection passed.
5. **Quote in message** adds a finding or a comment, with the commit it is
   about, to the Composer.
6. **Publish comment** is a separate write to GitHub. With local storage,
   each project keeps one comment draft per pull request on this device.
   Close the editor to keep it, or clear the text to discard it. A draft for
   an earlier commit stays tied to it until you choose **Use for current
   commit**. This keeps the editor open for review. The backend checks the
   current head before submitting the inspected SHA. A concurrent head change
   during submission can leave the review on the earlier commit. When GitHub
   does not confirm the comment, the draft retains the warning. Look for it
   there before publishing it again. If a comment or inline finding cannot be
   kept on this device, choose **Retry** before leaving the pull request.

Task Overview shows a saved PR only for a unique match on head repository,
branch and commit. The review reads current access before serving retained
work. A missing file patch can mean GitHub omitted it. Use the inspected
base and head SHAs for exact content. Check `limitReached` on file lists.

### Project checks

Set the optional `review-checks` installation input to a JSON object keyed by
repository. The installed backend uses only these configured commands.

```json
{
  "owner/repo": {
    "environment": "macos-project-tools-2026-11",
    "checks": [
      {
        "name": "Tests",
        "command": "/bin/sh scripts/check.sh",
        "timeoutSeconds": 90
      }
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

Set `webhook-port` and secret `webhook-secret` together. Forward
`POST /github/review-webhook` through a trusted HTTPS endpoint to the
loopback listener. Preserve the raw JSON body and GitHub signature headers.
Use the same secret in the App. See [delivery validation](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries).

The backend verifies the signature before parsing. A synchronization event
for a followed PR records its exact base and head before acknowledgement.
Polling covers missed events. A delayed delivery can add a historical
revision without changing the current publication target.

## Writes and recovery

- Preserve omitted fields on edits. Empty bodies and empty label or assignee
  lists clear those values. Re-read before replacing metadata. Closing a
  duplicate requires the canonical issue's global `id` in `duplicateIssueId`.
- Reviews require `commitId` and an event. `REQUEST_CHANGES` and `COMMENT`
  need a body. Inline locations use the inspected path, line and side.
  PR creation uses existing branches.
- Direct merges require `headSha` and `mergeMethod`. A changed head returns a
  conflict. Confirm completion from the returned merge SHA.

The [write path](backend/mutations.go) records the command and original input
before its only remote dispatch, and its receipt states how the write ended.
A refusal means GitHub changed nothing. After a disconnect, timeout, redirect,
server error or malformed acknowledgement the write ends as unconfirmed and
says why. Check GitHub before writing again, because a similar issue or
comment cannot prove which command produced it.

## Development

Update the [contract publisher](contractgen) and run `make generate` for API
changes. From the repository root run `go test -count=1 ./plugins/github/backend`.
The suite uses local Git repositories, temporary databases and loopback HTTP.
