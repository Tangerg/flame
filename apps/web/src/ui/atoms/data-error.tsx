import { iconGlyph, type IconName } from "@/ui/icons/index";
import { type CSSProperties, type RefObject } from "react";
import { useT } from "@/lib/i18n/index";
import { failureText, isUnsupportedMethod } from "@/lib/rpcErrors";
import { handoffFocus, Button } from "@flame/ui";
import { EmptyState, type EmptyStateAlign, type EmptyStateSize } from "@flame/ui/empty-state";
export interface UnsupportedConfig {
  icon?: IconName;
  title?: string;
  sub?: string;
  size?: EmptyStateSize;
}

interface Props {
  failure?: unknown;
  unsupported?: UnsupportedConfig;
  focusTarget?: RefObject<HTMLElement | null>;
  onRetry?: () => void;
  retryLabel?: string;
  title?: string;
  sub?: string;
  size?: EmptyStateSize;
  align?: EmptyStateAlign;
  style?: CSSProperties;
}

export function DataError({
  failure,
  unsupported,
  focusTarget,
  onRetry,
  retryLabel,
  title,
  sub,
  size,
  align,
  style,
}: Props) {
  const t = useT();
  if (failure != null && isUnsupportedMethod(failure)) {
    return (
      <EmptyState
        icon={iconGlyph(unsupported?.icon ?? "alert")}
        tone="warning"
        title={unsupported?.title ?? t("runtime.unsupported.title")}
        sub={unsupported?.sub ?? t("runtime.unsupported.sub")}
        size={unsupported?.size}
        align={align}
        style={style}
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
      style={style}
      action={
        onRetry && (
          <Button
            onClick={(event) => {
              const retiring = event.currentTarget;
              handoffFocus(
                retiring,
                focusTarget?.current ?? retiring.parentElement?.closest<HTMLElement>("[tabindex]"),
              );
              onRetry();
            }}
            variant="tertiary"
            size="sm"
          >
            {retryLabel ?? t("common.retry")}
          </Button>
        )
      }
    />
  );
}
