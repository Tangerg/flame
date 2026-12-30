import { createContext, use, useLayoutEffect } from "react";

export interface Startup {
  /** Keeps the window behind its mark until the returned function is called. */
  hold(): () => void;
  /** The page is there, so everything that holds the window back has said so. */
  arrive(): void;
}

const StartupContext = createContext<Startup | null>(null);
export const StartupProvider = StartupContext.Provider;

/** Keeps a starting window behind its mark while `waiting`, so that it opens in one piece. */
export function useStartupHold(waiting: boolean): void {
  const startup = use(StartupContext);
  useLayoutEffect(() => (waiting ? startup?.hold() : undefined), [startup, waiting]);
}

/** Lets the window show once nothing holds it back any more. */
export function useStartupArrival(): void {
  const startup = use(StartupContext);
  useLayoutEffect(() => startup?.arrive(), [startup]);
}
