# Plugin builds

Use `@flame/plugin-build` as a development dependency. The
[component entry](../component/README.md#build-the-declared-entry) uses the
installed Component SDK's browser profile. The
[backend entry](../backend/README.md) uses the installed Backend SDK's
bootstrap and Node target. Install only the SDKs the package uses.

Both builders check module requests before removing unused code. Name
dependencies with string literals. Parentheses and TypeScript assertions
do not change the name. A missing module or a computed path fails the
build, including in an unused branch.

Run `npm run check --workspace @flame/plugin-build` in the repository.
The release and author tests in `tooling/plugins` also exercise the
standalone packaging entry points.
