import { clsx } from "clsx";

type StateClassName<State> =
  | string
  | ((state: State) => string | undefined)
  | undefined;

// HeroUI's BEM classes come first so a consumer class (including StyleX atoms) can refine them.
export function composeClassName<State>(
  base: string,
  className: StateClassName<State>,
): string | ((state: State) => string) {
  return typeof className === "function"
    ? (state: State) => clsx(base, className(state))
    : clsx(base, className);
}
