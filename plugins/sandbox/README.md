# Native sandbox

`flame.sandbox` runs a bounded `/bin/sh` script in a fresh private scratch
directory through the native confinement mechanism. The model calls it as
`sandbox_execute` through the Runtime's approval and Run lifecycle.
`plugins.call` clients may query `limits`.

`limits` publishes actual platform availability and bounds. Today the native
backend is macOS Seatbelt; other platforms refuse explicitly. A script reads
only its scratch directory and the system paths of the native runner, and
writes only its scratch directory. Networking is denied and inherited
credentials are removed from the child environment. No CPU, memory or
process-count quota is promised.

Scripts are nonblank UTF-8 without NUL, at most 64 KiB, with an explicit timeout
between 1 and 30,000 ms. Each stream retains at most the native runner's 256 KiB
capture plus its truncation marker. Valid UTF-8 output remains text; other bytes
are encoded as base64 with an explicit encoding tag. A nonzero exit status is a
result like any other. A script that reaches its time limit reports `timed_out`.

A script changes nothing outside the directory that is removed with it, so the
Tool is a query and retains no receipt: stopping a call kills the command group,
and an interrupted call leaves nothing to look up. A crash of the backend can
leave a scratch directory behind in the installation's data.

Run `make generate` after changing the [contract source](contractgen), and use the
[shared build workflow](../README.md#build-a-distribution).
