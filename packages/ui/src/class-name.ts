import { clsx } from "clsx";

/** The look of a control by its state, beside the class of its caller. */
export function composeClassName<State>(
  look: (state: State) => string | undefined,
  className: string | undefined,
) {
  return (state: State) => clsx(look(state), className);
}
