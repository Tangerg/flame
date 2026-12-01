#!/bin/sh
set -eu

distribution=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
label=io.github.tangerg.flame.runtime
domain="gui/$(id -u)"
agents="$HOME/Library/LaunchAgents"
plist="$agents/$label.plist"
mkdir -p "$agents"
umask 077
candidate=$(mktemp "$agents/.$label.XXXXXX")
trap 'rm -f "$candidate"' EXIT
/usr/bin/plutil -create xml1 "$candidate"
/usr/bin/plutil -insert Label -string "$label" "$candidate"
/usr/bin/plutil -insert ProgramArguments -json '[]' "$candidate"
/usr/bin/plutil -insert ProgramArguments.0 -string "$distribution/flame-runtime" "$candidate"
/usr/bin/plutil -insert EnvironmentVariables -json '{}' "$candidate"
/usr/bin/plutil -insert EnvironmentVariables.FLAME_SERVER_WEBDIRECTORY -string "$distribution/web" "$candidate"
if [ -n "${FLAME_HOME:-}" ]; then
  /usr/bin/plutil -insert EnvironmentVariables.FLAME_HOME -string "$FLAME_HOME" "$candidate"
fi
/usr/bin/plutil -insert RunAtLoad -bool YES "$candidate"
/usr/bin/plutil -lint "$candidate" >/dev/null
if /bin/launchctl print "$domain/$label" >/dev/null 2>&1; then
  printf '%s\n' "Stop the current service with launchctl bootout $domain/$label before replacing its distribution." >&2
  exit 1
fi
mv -f "$candidate" "$plist"
/bin/launchctl bootstrap "$domain" "$plist"
