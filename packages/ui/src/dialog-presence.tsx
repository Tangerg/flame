import {
  Children,
  createContext,
  Fragment,
  useMemo,
  useState,
  type ReactNode,
} from "react";

interface Presence {
  leaving: boolean;
  left(): void;
}

export const DialogPresenceContext = createContext<Presence | undefined>(
  undefined,
);

/**
 * Lets a dialog leave the way it came although its owner has stopped rendering
 * it. Until it has left it shows what it showed last.
 */
export function DialogPresence({ children }: { children: ReactNode }) {
  const present = Children.toArray(children).length > 0;
  const [shown, setShown] = useState({ present, children, opening: 0 });
  if (shown.present !== present || (present && shown.children !== children)) {
    setShown({
      present,
      children: present ? children : shown.children,
      // A dialog opened again while the last one leaves starts afresh.
      opening: shown.opening + (present && !shown.present ? 1 : 0),
    });
  }
  const presence = useMemo(
    () => ({
      leaving: !present,
      left: () =>
        setShown((current) =>
          current.present ? current : { ...current, children: null },
        ),
    }),
    [present],
  );
  return (
    <DialogPresenceContext value={presence}>
      <Fragment key={shown.opening}>{shown.children}</Fragment>
    </DialogPresenceContext>
  );
}
