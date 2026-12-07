import { type KeyValueStore } from "@/extensions/storage";

export interface AmbientShell {
  readonly storage: KeyValueStore;
}
