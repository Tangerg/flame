#!/bin/sh
set -eu

# Reuses a Runtime that already serves the local endpoint and stops only the
# Runtime this script started, so an installed or separately run one survives.
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)
platform="$(go env GOOS)-$(go env GOARCH)"
runtime="$root/out/runtime/$platform/flame-runtime"
cli="$root/out/cli/$platform/flame"
endpoint=http://127.0.0.1:17171
log="$root/out/dev-cli-runtime.log"
startup_seconds=120
drain_seconds=15

for binary in "$runtime" "$cli"; do
	if [ ! -x "$binary" ]; then
		echo "dev-cli: $binary is missing; run make build-runtime build-cli" >&2
		exit 1
	fi
done

ready() {
	curl -fsS -o /dev/null "$endpoint/health/ready" 2>/dev/null
}

stop_runtime() {
	kill -TERM "$pid" 2>/dev/null || return 0
	waited=0
	while kill -0 "$pid" 2>/dev/null; do
		if [ "$waited" -ge "$((drain_seconds * 2))" ]; then
			# Runtime treats a second signal as a request to exit without draining.
			echo "dev-cli: Runtime still draining after ${drain_seconds}s; stopping it; log: $log" >&2
			kill -TERM "$pid" 2>/dev/null || true
			break
		fi
		sleep 0.5
		waited=$((waited + 1))
	done
	wait "$pid" 2>/dev/null || true
}

if ! ready; then
	# The launch directory supplies runtime/config/config.yaml when the data
	# directory has no configuration of its own.
	(cd "$root/runtime" && exec "$runtime") </dev/null >"$log" 2>&1 &
	pid=$!
	trap stop_runtime EXIT
	trap 'exit 129' HUP
	trap 'exit 130' INT
	trap 'exit 143' TERM
	deadline=$(($(date +%s) + startup_seconds))
	until ready; do
		if ! kill -0 "$pid" 2>/dev/null; then
			echo "dev-cli: Runtime exited during startup; log: $log" >&2
			tail -n 20 "$log" >&2
			exit 1
		fi
		if [ "$(date +%s)" -ge "$deadline" ]; then
			echo "dev-cli: Runtime was not ready within ${startup_seconds}s; log: $log" >&2
			exit 1
		fi
		sleep 0.5
	done
fi

"$cli"
