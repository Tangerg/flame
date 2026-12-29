/**
 * Lends the storage of this origin to values the next start can do without. A browser may
 * forbid it or have no room left, and outside a browser there is none: the caller then gets
 * undefined and goes on.
 */
export function withLocalStorage<T>(use: (storage: Storage) => T): T | undefined {
  try {
    return typeof localStorage === "undefined" ? undefined : use(localStorage);
  } catch (error) {
    if (
      error instanceof DOMException &&
      (error.name === "SecurityError" || error.name === "QuotaExceededError")
    ) {
      return undefined;
    }
    throw error;
  }
}
