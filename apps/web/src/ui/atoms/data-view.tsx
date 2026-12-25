import { iconGlyph } from "@/ui/icons/index";
import { type CSSProperties, type ReactNode, type RefObject } from "react";
import { type IconName } from "@/ui/icons/index";
import { useT } from "@/lib/i18n/index";
import { SkeletonList } from "@flame/ui";
import { EmptyState, type EmptyStateAlign, type EmptyStateSize } from "@flame/ui/empty-state";
import { DataError, type UnsupportedConfig } from "@/ui/atoms/data-error";
interface EmptyConfig {
  icon?: IconName;
  title: string;
  sub?: string;
  size?: EmptyStateSize;
  align?: EmptyStateAlign;
  style?: CSSProperties;
}

interface Props<T> {
  items: T[] | undefined;
  isLoading: boolean;
  failure?: unknown;
  empty?: EmptyConfig;
  unsupported?: UnsupportedConfig;
  error?: Partial<Omit<EmptyConfig, "icon">> & { retryLabel?: string };
  focusTarget?: RefObject<HTMLElement | null>;
  onRetry?: () => void;
  children: (items: T[]) => ReactNode;
}

export function DataView<T>({
  items,
  isLoading,
  failure,
  empty,
  unsupported,
  error,
  focusTarget,
  onRetry,
  children,
}: Props<T>) {
  const t = useT();
  if (isLoading) return <SkeletonList label={t("common.loading")} />;
  if (failure != null) {
    return (
      <DataError
        failure={failure}
        unsupported={unsupported}
        focusTarget={focusTarget}
        onRetry={onRetry}
        {...error}
      />
    );
  }
  if (!items || items.length === 0) {
    return empty ? <EmptyState {...empty} icon={iconGlyph(empty.icon)} /> : null;
  }
  return <>{children(items)}</>;
}
