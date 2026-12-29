import type { Contributor } from "./definePlugin";
import { LAYOUT_SLOT, type LayoutSlotSpec } from "./layout";
export function contributeLayout(ctx: Contributor, slot: string, spec: LayoutSlotSpec): void {
  ctx.add(LAYOUT_SLOT, { slot, spec }, { id: `${slot}#${spec.id}` });
}
