import type { ReactNode, RefObject } from "react";
import type { Request } from "@flame/runtime-client/wire";
import type { RequestCardHandle } from "@flame/ui";

export interface RequestFormProps<Kind extends Request["kind"] = Request["kind"]> {
  request: Extract<Request, { kind: Kind }>;
  /** Who asks, where it is not the conversation itself. */
  asker?: ReactNode;
  /** Beside the question, such as how many more wait. */
  note?: string;
  handle: RefObject<RequestCardHandle | null>;
}
