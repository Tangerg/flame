.DEFAULT_GOAL := help
COMMANDS := setup generate check check-generated check-native check-author dev-web dev-desktop build-runtime build-cli package-desktop
.PHONY: help $(COMMANDS) stage-web dev-runtime run-cli run-desktop stop-runtime
help:
	@echo '$(COMMANDS) dev-runtime run-cli run-desktop stop-runtime'
# Runtime fixture sockets must fit the Unix address limit on macOS.
check check-generated check-native check-author: export TMPDIR := /tmp
$(COMMANDS) stage-web:
	node tooling/workspace.mjs $@

dev-runtime:
	@distribution="$(CURDIR)/out/runtime/$$(go env GOOS)-$$(go env GOARCH)"; \
	FLAME_SERVER_WEBDIRECTORY="$$distribution/web" exec "$$distribution/flame-runtime"

run-cli:
	@tooling/run-local.sh cli

run-desktop:
	@tooling/run-local.sh desktop

stop-runtime:
	@tooling/run-local.sh stop
