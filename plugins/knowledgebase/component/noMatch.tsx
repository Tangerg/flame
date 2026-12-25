import type { Translate } from "@flame/component-sdk";
import { Button, EmptyState, type IconGlyph } from "@flame/ui";

/** A search that leaves nothing, with the way out of it. */
export const NoMatch = ({
  icon,
  title,
  onClear,
  t,
}: {
  icon: IconGlyph;
  title: string;
  onClear(): void;
  t: Translate;
}) => (
  <EmptyState
    icon={icon}
    size="compact"
    title={title}
    action={
      <Button variant="tertiary" size="sm" onClick={onClear}>
        {t("common.clearSearch")}
      </Button>
    }
  />
);
