import {
  createContext,
  use,
  useEffect,
  useState,
  type ComponentType,
  type FunctionComponent,
  type ReactNode,
} from "react";

/** What stands in for a part of the window until it can draw. */
export const Waiting = createContext<ReactNode>(null);

/**
 * A component whose code arrives on first use, with {@link Waiting} in its place.
 * React's `lazy` keeps a fallback up for 300 ms even when the code takes ten.
 */
export function deferred<P extends object>(load: () => Promise<ComponentType<P>>) {
  let arrived: ComponentType<P> | undefined;
  let ready: Promise<ComponentType<P>> | undefined;
  const request = (source = load) => {
    // Wake all waiting rows together. Separate imports can resolve on opposite
    // sides of the list's first measurement, even for the same module.
    ready ??= Promise.resolve()
      .then(source)
      .then(
        (part) => (arrived = part),
        (error: unknown) => {
          ready = undefined;
          throw error;
        },
      );
    return ready;
  };
  const Deferred: FunctionComponent<P> = (props) => {
    const waiting = use(Waiting);
    const [Part, setPart] = useState(() => arrived);
    const [failure, setFailure] = useState<{ error: unknown }>();
    useEffect(() => {
      if (Part) return;
      request().then(
        (part) => setPart(() => part),
        (error: unknown) => setFailure({ error }),
      );
    }, [Part]);
    if (failure) throw failure.error;
    if (!Part) return waiting;
    return (
      <Waiting value={null}>
        <Part {...props} />
      </Waiting>
    );
  };
  return Object.assign(Deferred, { request, loaded: () => arrived !== undefined });
}
