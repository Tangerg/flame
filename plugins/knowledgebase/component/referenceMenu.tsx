import type { Translate } from "@flame/component-sdk";
import { Link, Quote } from "@flame/icons/react";
import { CopyMenu, MoreMenu } from "@flame/ui";

/** Quoting a record and sharing its revision are independent actions. */
export function ReferenceMenu({
  onQuote,
  link,
  t,
}: {
  onQuote?: () => void;
  link?: string;
  t: Translate;
}) {
  if (!onQuote && !link) return null;
  return (
    <MoreMenu label={t("more")}>
      {onQuote && (
        <MoreMenu.Item icon={Quote} label={t("quote")} onClick={onQuote} />
      )}
      {link && (
        <CopyMenu.Item icon={Link} label={t("link.copy")} material={link} />
      )}
    </MoreMenu>
  );
}
