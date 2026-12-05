# Runtime documentation

Runtime documentation describes only the current system.

- [`ARCHITECTURE.md`](ARCHITECTURE.md) defines product ownership, dependency direction, execution, persistence, protocol, and lifecycle boundaries.
- [`../contract/API_REFERENCE.md`](../contract/API_REFERENCE.md) is the generated human-readable operation index.
- [`../contract/openrpc.json`](../contract/openrpc.json) and [`../contract/schema.json`](../contract/schema.json) describe the machine-readable Runtime Protocol.
- `make generate` writes the operation manifest to `out/runtime/contract/manifest.json` from the same registry.
- [`../README.md#module-instructions`](../README.md#module-instructions) contains mandatory module rules.
- [`../../DEVELOPMENT.md`](../../DEVELOPMENT.md) defines verification, live DeepSeek checks, dependency discipline, and reference-project use.

Implementation history, completed plans, capability ledgers, retrospectives, competitive research, and duplicated protocol prose belong in Git history, not the active architecture baseline.
