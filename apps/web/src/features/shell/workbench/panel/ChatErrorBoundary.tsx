import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import type { FallbackProps } from "react-error-boundary";
import { LoggingErrorBoundary } from "@/ui/atoms/logging-error-boundary";
import { useT } from "@/lib/i18n/index";
import { LiteralBlock, Notice } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";

const eb = stylex.create({
  frame: { margin: space.s5, maxWidth: "45rem", minWidth: 0 },
});

interface Props {
  resetKey?: unknown;
  label?: string;
  children: ReactNode;
}

function ChatErrorFallback({ error, resetErrorBoundary }: FallbackProps) {
  const t = useT();
  return (
    <div {...stylex.props(eb.frame)}>
      <Notice
        status="danger"
        title={t("chat.error.title")}
        action={{ label: t("chat.error.retry"), onClick: resetErrorBoundary }}
      >
        <LiteralBlock
          label={t("plugins.renderFailed.details")}
          text={error instanceof Error ? error.message : String(error)}
        />
      </Notice>
    </div>
  );
}

export function ChatErrorBoundary({ resetKey, label, children }: Props) {
  return (
    <LoggingErrorBoundary
      tag={`chat-error-boundary ${label ?? "chat"}`}
      fallback={ChatErrorFallback}
      resetKeys={resetKey === undefined ? [] : [resetKey]}
    >
      {children}
    </LoggingErrorBoundary>
  );
}
