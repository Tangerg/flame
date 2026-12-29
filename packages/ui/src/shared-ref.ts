import { useCallback, type Ref } from "react";

function give<T>(ref: Ref<T> | undefined, node: T): () => void {
  if (typeof ref === "function") {
    const release = ref(node);
    return typeof release === "function" ? release : () => void ref(null);
  }
  if (ref) ref.current = node;
  return () => {
    if (ref) ref.current = null;
  };
}

/**
 * Attaches a component's own ref along with its caller's. `own` must stay the
 * same between renders: a ref that changes detaches on every render, and a dialog
 * that closes in that commit would find the caller's empty and lose the focus.
 */
export function useSharedRef<T>(own: Ref<T>, ref: Ref<T> | undefined) {
  return useCallback(
    (node: T | null) => {
      if (node === null) return;
      const releases = [own, ref].map((target) => give(target, node));
      return () => {
        for (const release of releases) {
          release();
        }
      };
    },
    [own, ref],
  );
}
