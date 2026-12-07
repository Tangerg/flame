import * as stylex from "@stylexjs/stylex";
import { Button, Tooltip } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { Icon, SectionLabel } from "@/ui/index";

const styles = stylex.create({
  label: { paddingInlineStart: space.s2, paddingInlineEnd: space.s1 },
  listGap: { paddingBlockEnd: space.s2 },
});

export function CollectionHeader({
  title,
  actionLabel,
  empty,
  disabled,
  onAction,
}: {
  title: string;
  actionLabel: string;
  empty: boolean;
  disabled: boolean;
  onAction: () => void;
}) {
  return (
    <SectionLabel
      className={stylex.props(styles.label, !empty && styles.listGap).className}
      trailing={
        <Tooltip label={actionLabel} disabled={empty || disabled}>
          <Button
            variant="ghost"
            size={empty ? "xs" : "icon-sm"}
            quiet={!empty}
            aria-label={actionLabel}
            disabled={disabled}
            onClick={onAction}
          >
            <Icon name="plus" size="xs" />
            {empty && actionLabel}
          </Button>
        </Tooltip>
      }
    >
      {title}
    </SectionLabel>
  );
}
