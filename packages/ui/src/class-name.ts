import { clsx } from "clsx";

type StateClassName<State> =
  string | ((state: State) => string | undefined) | undefined;

export function composeClassName<State>(
  base: StateClassName<State>,
  className: StateClassName<State>,
): string | ((state: State) => string) {
  if (typeof base === "function" || typeof className === "function") {
    return (state: State) =>
      clsx(
        typeof base === "function" ? base(state) : base,
        typeof className === "function" ? className(state) : className,
      );
  }
  return clsx(base, className);
}
