import { type Contributor } from "@/extensions/definePlugin";
import { LAYOUT_SLOT } from "@/extensions/layout";
import { type LayoutSlotSpec } from "@/extensions/layout";
export function contributeLayout(ctx: Contributor, slot: string, spec: LayoutSlotSpec): void {
  ctx.add(LAYOUT_SLOT, { slot, spec }, { id: `${slot}#${spec.id}` });
}
