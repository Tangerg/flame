import type { Material, Method, Work } from "./operations";

/** What the reader is about to do, in a dialog. */
export type Task =
  /** The identity is chosen beforehand, so that nothing is added twice. */
  | { kind: "add"; id: string }
  | { kind: "replace" | "move" | "delete"; material: Material }
  | {
      kind: "correct";
      material: Material;
      /** The version whose text is corrected. */
      base: number;
      page: number;
      text: string;
    }
  /** Accepts a new deliverable, or an earlier one again. */
  | { kind: "accept"; work?: Work; method?: Method };
