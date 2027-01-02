import * as stylex from "@stylexjs/stylex";
import type { ReactNode } from "react";
import type { FallbackProps } from "react-error-boundary";
import { LoggingErrorBoundary } from "@/ui/atoms/logging-error-boundary";
import { useT } from "@/lib/i18n/index";
import { bequeathFocus, Button } from "@flame/ui";
import { readingColumn as rc } from "./readingColumn";
import { color, radius, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
const teb = stylex.create({
  frame: { paddingBlock: space.s2 },
  card: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s3,
    borderRadius: radius.lg,
    backgroundColor: surface.dangerSoft,
    paddingInline: space.s4,
    paddingBlock: space.s3,
  },
  label: { color: color.dangerSoftForeground },
});

function TurnErrorFallback({ resetErrorBoundary }: FallbackProps) {
  const t = useT();
  return (
    <div ref={bequeathFocus} {...stylex.props(rc.box, rc.gutter, teb.frame)}>
      <div role="alert" {...stylex.props(teb.card, typeStep.uiMd)}>
        <span {...stylex.props(teb.label)}>{t("chat.error.title")}</span>
        <Button onClick={() => resetErrorBoundary()} variant="tertiary" size="sm">
          {t("chat.error.retry")}
        </Button>
      </div>
    </div>
  );
}

interface Props {
  resetKey: unknown;
  children: ReactNode;
}

export function TurnErrorBoundary({ resetKey, children }: Props) {
  return (
    <LoggingErrorBoundary
      tag="turn-error-boundary"
      fallback={TurnErrorFallback}
      resetKeys={[resetKey]}
    >
      {children}
    </LoggingErrorBoundary>
  );
}
