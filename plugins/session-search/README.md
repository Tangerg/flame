# Session search

`flame.session-search` finds sessions by what was said in them. In the
workbench, matching messages follow the other results of Search workbench
(`Mod+K`), and choosing one opens its session at that message. In the terminal,
`/session-search <words>` lists them. The agent has `sessions_search` and
`sessions_read`.

## What a search finds

A message matches when it contains every word. A word also stands for longer
ones that begin with it. Case and Latin accents do not count. In Chinese and
Japanese, which put no space between words, any run of characters matches.
Each session appears once with its newest match, newest first, at most twenty of
them. The agent can also list every match within one session. To continue
`sessions_search`, pass `next_cursor` as `cursor` with the same filters.
`before` sets a time limit on the messages considered for the whole search.
Paging preserves each session's match count.

`sessions_read` returns messages around a match. The first unread message
on either side supplies `earlier_message_id` or `later_message_id`. Use it
as `message_id` to continue, even when one long answer fills the page.

The search covers what people and the agent wrote in finished Runs.
It matches user text as entered and the visible words of Markdown replies.
Link labels are searchable. Hidden destinations stay in the original message,
which `sessions_read` returns with the Markdown intact. Thinking,
tool calls and their results, attached files and subagents are left out. So is a
message longer than one response can carry.

The agent searches the sessions of its project, or of its folder when it has no
project. It can widen a search to all of them. People always search all.

## The index

Runtime owns the messages. The [index](internal/history) in
`PLUGIN_DATA/index-*.db` only knows which words stand where. Every excerpt is
read from Runtime when it is shown, so a message that was deleted or rolled back
never appears.

The [follower](backend/follower.go) watches sessions. When the subscription
opens, it checks the catalog one page at a time. Only sessions with a finished
root Run belong in the index. For each changed history it asks Runtime for
messages after the newest indexed ordinal. Results say they are incomplete
while the index catches up or if a session could not be read.

The file can be deleted while the plugin is off. It is then built again. A
release with another layout does the same.
