import {
  createContext,
  use,
  useCallback,
  useLayoutEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";

interface ReloadMessage {
  isSaid: boolean;
  say: () => () => void;
}

const ReloadMessageContext = createContext<ReloadMessage>({ isSaid: false, say: () => () => {} });

/** Holds a view and the composer, so that one of them alone asks to reload the window. */
export function ReloadMessageScope({ children }: { children: ReactNode }) {
  const [views, setViews] = useState(0);
  const say = useCallback(() => {
    setViews((count) => count + 1);
    return () => setViews((count) => count - 1);
  }, []);
  const message = useMemo(() => ({ isSaid: views > 0, say }), [views, say]);
  return <ReloadMessageContext value={message}>{children}</ReloadMessageContext>;
}

/** Whether a view on screen asks for it. */
export function useReloadIsSaid(): boolean {
  return use(ReloadMessageContext).isSaid;
}

/** For a view that asks for it in its own place. */
export function useSayReload(says: boolean): void {
  const { say } = use(ReloadMessageContext);
  useLayoutEffect(() => (says ? say() : undefined), [says, say]);
}
