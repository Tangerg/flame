import type { Translate } from "@flame/component-sdk";
import { Link } from "@flame/icons/react";
import { MoreMenu, useCopy } from "@flame/ui";

export function CopyLinkItem({ link, t }: { link: string; t: Translate }) {
  const copy = useCopy(link, t("link.copy"));
  return (
    <MoreMenu.Item
      icon={Link}
      label={t("link.copy")}
      onClick={() => void copy()}
    />
  );
}
