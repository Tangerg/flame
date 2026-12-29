import type { KeyValueStore } from "./storage";

export interface AmbientShell {
  readonly storage: KeyValueStore;
}
