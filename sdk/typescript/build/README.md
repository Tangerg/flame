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

## React components

The component builder runs the React Compiler over every component and hook,
as Flame does over its own. A render then repeats only the work whose inputs
have changed. Write plain components. `useMemo`, `useCallback` and `memo` are
for a value whose identity something else relies on, such as an effect.

The compiler leaves a function that it cannot follow as it was written. That
changes nothing but its speed. It passes over a function that

- reads or writes a ref while it renders. Give a prop that holds one a name
  that ends in `Ref`, and an effect may write to it.
- has a `finally`, or a condition or `throw` inside a `try`. Move that work out
  of the component or chain the promise.
- names other dependencies by hand than those it reads.

A compiled component keeps what a call returned until its arguments change, and
then takes the result for a new object. If a function returns the same one on
purpose, make it a hook. Read an object that changes in place from an effect or
with `useSyncExternalStore`. One that has to draw from such an object, like the
model of another library, starts with `"use no memo"`.

## Verify

Run `npm run check --workspace @flame/plugin-build` in the repository.
The release and author tests in `tooling/plugins` also exercise the
standalone packaging entry points.
