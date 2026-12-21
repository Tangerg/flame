#!/bin/sh
set -eu

# The Runtime started here outlives the client that started it, so the CLI and
# Desktop can share it; stop removes only that Runtime, never one started by
# make dev-runtime, a LaunchAgent or another tool.
root=$(CDPATH='' cd -- "$(dirname -- "$0")/.." && pwd -P)
os=$(go env GOOS)
arch=$(go env GOARCH)
runtime="$root/out/runtime/$os-$arch/flame-runtime"
endpoint=http://127.0.0.1:17171
pidfile="$root/out/run-local-runtime.pid"
log="$root/out/run-local-runtime.log"
startup_seconds=120
drain_seconds=15

usage() {
	echo "usage: $0 cli|desktop|stop" >&2
	exit 2
}

require() {
	if [ ! -e "$1" ]; then
		echo "run-local: $1 is missing; run make $2" >&2
		exit 1
	fi
}

ready() {
	curl -fsS -o /dev/null "$endpoint/v2/health/ready" 2>/dev/null
}

started_pid() {
	[ -f "$pidfile" ] || return 1
	pid=$(cat "$pidfile")
	# A recycled PID must not make stop signal an unrelated process.
	case "$(ps -p "$pid" -o command= 2>/dev/null)" in
	"$runtime"*) return 0 ;;
	esac
	rm -f "$pidfile"
	return 1
}

ensure_runtime() {
	if ready; then
		echo "run-local: using the Runtime serving $endpoint" >&2
		return 0
	fi
	if ! started_pid; then
		require "$runtime" build-runtime
		# The launch directory supplies runtime/config/config.yaml when the data
		# directory has no configuration of its own.
		(cd "$root/runtime" && exec nohup "$runtime") </dev/null >>"$log" 2>&1 &
		pid=$!
		echo "$pid" >"$pidfile"
		echo "run-local: started Runtime $pid; log: $log" >&2
	fi
	deadline=$(($(date +%s) + startup_seconds))
	until ready; do
		if ! kill -0 "$pid" 2>/dev/null; then
			rm -f "$pidfile"
			echo "run-local: Runtime exited during startup; log: $log" >&2
			tail -n 20 "$log" >&2
			exit 1
		fi
		if [ "$(date +%s)" -ge "$deadline" ]; then
			echo "run-local: Runtime was not ready within ${startup_seconds}s; log: $log" >&2
			exit 1
		fi
		sleep 0.5
	done
}

stop_runtime() {
	if ! started_pid; then
		echo "run-local: no Runtime started by make run-cli or make run-desktop is running" >&2
		return 0
	fi
	kill -TERM "$pid"
	if ! exited_within "$drain_seconds"; then
		# Runtime treats a second signal as a request to exit without draining.
		echo "run-local: Runtime still draining after ${drain_seconds}s; stopping it" >&2
		kill -TERM "$pid" 2>/dev/null || true
		if ! exited_within 5; then
			echo "run-local: Runtime $pid did not exit; log: $log" >&2
			exit 1
		fi
	fi
	rm -f "$pidfile"
	echo "run-local: stopped Runtime $pid" >&2
}

exited_within() {
	waited=0
	while kill -0 "$pid" 2>/dev/null; do
		[ "$waited" -lt "$(($1 * 2))" ] || return 1
		sleep 0.5
		waited=$((waited + 1))
	done
}

[ "$#" -eq 1 ] || usage
case "$1" in
cli)
	cli="$root/out/cli/$os-$arch/flame"
	require "$cli" build-cli
	ensure_runtime
	exec "$cli"
	;;
desktop)
	slug=$(sed -n 's/^[[:space:]]*"slug":[[:space:]]*"\([^"]*\)".*/\1/p' "$root/apps/desktop/build/product.generated.json")
	app="$root/out/desktop/darwin-$arch/$slug.app"
	require "$app" package-desktop
	ensure_runtime
	open "$app"
	;;
stop)
	stop_runtime
	;;
*)
	usage
	;;
esac
