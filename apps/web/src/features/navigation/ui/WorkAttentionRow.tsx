import type { ComponentProps } from "react";
import { NavRow } from "@flame/ui";
import type {
  OpenWorkAttention,
  WorkAttentionItem,
} from "@/features/navigation/application/workAttention";

/** One entry of a list the caller draws. */
export function WorkAttentionRow({
  item: { kind, id, sessionId, title, detail },
  icon,
  open,
}: {
  item: WorkAttentionItem;
  icon?: ComponentProps<typeof NavRow>["icon"];
  open: OpenWorkAttention;
}) {
  return (
    <li>
      <NavRow
        icon={icon}
        detail={<bdi>{detail}</bdi>}
        onClick={({ currentTarget }) => open({ kind, id, sessionId }, currentTarget)}
      >
        {title}
      </NavRow>
    </li>
  );
}
