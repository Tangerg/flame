# `flame.computer.v1`

Contract digest: `18d5b5a98f454bf536741778afbab1d6f6042468a6843fb535e0faf783e90ace`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.computer/close.v2` | command | installation | Human-only: revoke the exact control session, cancel pending permissions and execution, and join its original engine. Already dispatched external effects cannot be undone. |
| `flame.computer/context.v1` | query | installation | Read the current worker identity and original runtime instructions and js/js_reset schemas before execution. This never opens a session or grants application access. |
| `flame.computer/execute.v1` | command | installation | Execute js or js_reset on the exact accepted worker and surface. Arguments follow the captured upstream schema. An observed result is recorded; transport loss never authorizes replay. Reset discards the original JavaScript heap. |
| `flame.computer/history.v1` | query | installation | Read the operations that reached the computer, newest first. The oldest ones are dropped when the log needs their room. |
| `flame.computer/open.v2` | command | installation | Human-only: open one exclusive computer-control session on the Runtime host for the stated lease. Existing sessions are not replaced; expiry cancels and closes the engine. |
| `flame.computer/read.v2` | query | installation | Read the Runtime host and the current computer-control session. This does not start an engine or authorize computer access. |
| `flame.computer/reply.v1` | command | installation | Human-only: answer the exact live upstream permission request. The original runtime owns allowed scopes; canceled, settled or replaced requests cannot be answered. |
| `flame.computer/result.v1` | query | installation | Read what one operation was asked, who asked and how it ended. An absent outcome means that it still runs or that its end is unconfirmed. |
| `flame.computer/stop.v2` | command | installation | Human-only: interrupt the exact current operation and retire its engine before any later operation can run. A missing original result remains unknown. |
| `flame.computer/watch.v2` | query | installation | Observe bounded complete snapshots of the computer-control owner. Disconnecting this observation does not close the session. Stream chunks: schema.json#/$defs/WatchV2Chunk; final result: schema.json#/$defs/WatchV2Output. |
