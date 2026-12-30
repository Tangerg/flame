import * as stylex from "@stylexjs/stylex";
import { Component, useLayoutEffect, useState, type ErrorInfo, type ReactNode } from "react";
import { leaveStartupScreen } from "./startupScreen";
import { failureDiagnostics, failureMessage } from "@/lib/diagnostics";
import { t } from "@/lib/i18n/index";
import { FailureDetails } from "@/ui/index";
import { Button } from "@flame/ui";
import { color, leading, space, surface, type, weight } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  page: {
    boxSizing: "border-box",
    minHeight: "100vh",
    padding: space.s6,
    backgroundColor: surface.canvas,
    color: color.foreground,
  },
  card: {
    display: "flex",
    maxWidth: "26rem",
    flexDirection: "column",
    gap: space.s3,
    marginInline: "auto",
    marginBlockStart: "34vh",
  },
  title: { margin: 0, fontWeight: weight.semibold },
  body: {
    margin: 0,
    lineHeight: leading.prose,
    overflowWrap: "anywhere",
    color: color.foregroundSoft,
  },
  actions: { display: "flex", gap: space.s2 },
});

export const FAILURE_SCOPE = { startup: "startup", rootRender: "root-render" } as const;

type FailureScope = (typeof FAILURE_SCOPE)[keyof typeof FAILURE_SCOPE];

export function StartupFailure({
  scope,
  error,
  reload,
}: {
  scope: FailureScope;
  error: unknown;
  reload(): Promise<void>;
}) {
  const [pending, setPending] = useState(false);
  const [closeFailure, setCloseFailure] = useState<{ error: unknown }>();
  useLayoutEffect(() => leaveStartupScreen(document), []);
  const retry = async () => {
    if (pending) return;
    setPending(true);
    try {
      await reload();
    } catch (failure) {
      setCloseFailure({ error: failure });
    } finally {
      setPending(false);
    }
  };
  return (
    <main role="alert" {...stylex.props(styles.page)}>
      <div {...stylex.props(styles.card)}>
        <h1 {...stylex.props(styles.title, type.displaySm)}>{t("startup.failed.title")}</h1>
        <p {...stylex.props(styles.body, type.uiMd)}>{failureMessage(error)}</p>
        <div {...stylex.props(styles.actions)}>
          <Button
            variant="primary"
            isPending={pending}
            onClick={() => {
              void retry();
            }}
          >
            {t("common.retry")}
          </Button>
        </div>
        <FailureDetails diagnostics={failureDiagnostics(scope, error)} />
        {closeFailure && (
          <FailureDetails diagnostics={failureDiagnostics("client cleanup", closeFailure.error)} />
        )}
      </div>
    </main>
  );
}

export class RootBoundary extends Component<
  { children: ReactNode; reload(): Promise<void> },
  { error: unknown }
> {
  override state: { error: unknown } = { error: null };

  static getDerivedStateFromError(error: unknown) {
    return { error };
  }

  override componentDidCatch(error: unknown, info: ErrorInfo): void {
    console.error("[desktop] root render failed:", error, info.componentStack);
  }

  override render(): ReactNode {
    if (this.state.error === null) return this.props.children;
    return (
      <StartupFailure
        scope={FAILURE_SCOPE.rootRender}
        error={this.state.error}
        reload={this.props.reload}
      />
    );
  }
}
