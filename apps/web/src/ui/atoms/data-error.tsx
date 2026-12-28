import { iconGlyph } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";
import { failureText, isUnsupportedMethod } from "@/lib/rpcErrors";
import { handoffFocus, Button } from "@flame/ui";
import { EmptyState, type EmptyStateAlign, type EmptyStateSize } from "@flame/ui/empty-state";

interface Props {
  failure: unknown;
  onRetry?: () => void;
  title?: string;
  sub?: string;
  size?: EmptyStateSize;
  align?: EmptyStateAlign;
}

export function DataError({ failure, onRetry, title, sub, size, align }: Props) {
  const t = useT();
  if (failure != null && isUnsupportedMethod(failure)) {
    return (
      <EmptyState
        icon={iconGlyph("alert")}
        tone="warning"
        title={t("runtime.unsupported.title")}
        sub={t("runtime.unsupported.sub")}
        align={align}
      />
    );
  }
  return (
    <EmptyState
      icon={iconGlyph("alert")}
      tone="danger"
      title={title ?? t("dataView.error.title")}
      sub={sub ?? failureText(failure, t("rpcError.unreachable"))}
      size={size}
      align={align}
      action={
        onRetry && (
          <Button
            onClick={(event) => {
              const retiring = event.currentTarget;
              handoffFocus(retiring, retiring.parentElement?.closest<HTMLElement>("[tabindex]"));
              onRetry();
            }}
            variant="tertiary"
            size="sm"
          >
            {t("common.retry")}
          </Button>
        )
      }
    />
  );
}
