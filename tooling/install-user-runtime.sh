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
# A service starts without what the shell knows of the programs, the language
# and the network.
for name in $(env | sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' | sort -u); do
  case $name in
    PATH | LANG | LC_* | TZ | XDG_* | SSL_CERT_DIR | SSL_CERT_FILE | \
      ALL_PROXY | HTTPS_PROXY | HTTP_PROXY | NO_PROXY | all_proxy | https_proxy | http_proxy | no_proxy) ;;
    *) continue ;;
  esac
  # A line of a longer value can look like a variable.
  value=$(printenv "$name") || continue
  /usr/bin/plutil -insert "EnvironmentVariables.$name" -string "$value" "$candidate"
done
/usr/bin/plutil -insert RunAtLoad -bool YES "$candidate"
/usr/bin/plutil -lint "$candidate" >/dev/null
if /bin/launchctl print "$domain/$label" >/dev/null 2>&1; then
  printf '%s\n' "Stop the current service with launchctl bootout $domain/$label before replacing its distribution." >&2
  exit 1
fi
mv -f "$candidate" "$plist"
/bin/launchctl bootstrap "$domain" "$plist"
