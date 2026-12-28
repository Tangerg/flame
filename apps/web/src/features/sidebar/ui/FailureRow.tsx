import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { NavRow, handoffFocus } from "@flame/ui";
import { color, type } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { isUnsupportedMethod } from "@/lib/rpcErrors";

const styles = stylex.create({ retry: { color: color.foreground } });

export function FailureRow({
  failure,
  title,
  onRetry,
}: {
  failure: unknown;
  title: string;
  onRetry(): void;
}) {
  const t = useT();
  const unsupported = isUnsupportedMethod(failure);
  return (
    <NavRow
      icon={iconGlyph("alert")}
      tone="failed"
      disabled={unsupported}
      trailing={
        !unsupported && <span {...stylex.props(styles.retry, type.uiSm)}>{t("common.retry")}</span>
      }
      onClick={({ currentTarget }) => {
        handoffFocus(currentTarget, currentTarget.closest<HTMLElement>("[tabindex='-1']"));
        onRetry();
      }}
    >
      {title}
    </NavRow>
  );
}
