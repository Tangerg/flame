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
  const request = async () => (arrived ??= await load());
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
  return Object.assign(Deferred, { request });
}
