import {
  useCallback,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type ComponentType,
  type ReactNode,
  type Ref,
  type RefObject,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";
import { FailureDetails, SkeletonList } from "@/ui/index";
import { Waiting } from "@/ui/deferred";
import { Button, EmptyState, handoffFocus, useContentVisible, useFieldVisibility } from "@flame/ui";
import { type MessageKey, useT } from "@/lib/i18n/index";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { readingColumn } from "@/features/chat/public/message/rendering";
import { useRuntime, useRuntimeGeneration } from "@/features/connection/public/runtime";
import {
  runtimeTokenProblem,
  useRuntimeServiceStatus,
} from "@/features/connection/public/serviceStatus";
import { paneStyles } from "@/features/shell/workbench/panel/ConversationPane";
import { RuntimeConnectionNotice } from "@/features/shell/workbench/panel/RuntimeConnectionNotice";
import { AgentDockPanel } from "@/ui/agent/context-dock";
import { type InstalledViewIssue, useEnableViewPlugin } from "@/features/plugins/public/views";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import {
  restoreWorkspaceViewFocus,
  workspaceViewAttribute,
} from "@/features/workspace/public/viewReloadFocus";
import { color, edge, layout, type } from "@flame/ui/tokens.stylex";
interface Props {
  viewId: string;
  component?: ComponentType;
  issue?: InstalledViewIssue;
  title: string;
  presentation: "dock" | "main" | "companion";
  insetFocusEdge?: boolean;
  onClose?: (origin: HTMLElement) => void;
  ref?: Ref<HTMLDivElement>;
}

const styles = stylex.create({
  // Keep a Panel's gutters so the placeholder starts where the view's content will.
  pending: {
    paddingInline: {
      default: layout.pageGutter,
      "@container (max-width: 600px)": layout.compactGutter,
    },
  },
  viewport: {
    display: "flex",
    flex: 1,
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
  insetFocusEdge: {
    // Clip scrolling content before the reserved inset focus perimeter.
    borderWidth: {
      default: edge.focusInset,
      ":has(> * > [data-edge-to-edge])": 0,
    },
    borderStyle: "solid",
    borderColor: "transparent",
  },
  dockConnection: {
    margin: 0,
    paddingInline: layout.compactGutter,
    paddingBlock: layout.compactGutter,
    color: color.muted,
  },
  recovery: { paddingInline: layout.compactGutter },
  actions: { display: "flex", flexWrap: "wrap", gap: layout.contentGap },
});

const RECOVERY_MESSAGES = {
  disabled: "workspace.view.unavailable.disabled",
  uninstalled: "workspace.view.unavailable.uninstalled",
  removed: "workspace.view.unavailable.removed",
  unverified: "packages.releaseUnavailable",
  failed: "packages.module.failed",
} satisfies Record<Exclude<InstalledViewIssue["kind"], "checking">, MessageKey>;

function WorkspaceViewRecovery({
  issue,
  panel,
  onClose,
}: Pick<Props, "issue" | "onClose"> & { panel: RefObject<HTMLDivElement | null> }) {
  const t = useT();
  const workspace = useWorkspace();
  const failure = issue?.kind === "failed" ? issue.failure : undefined;
  const { enable, pending, error } = useEnableViewPlugin(
    issue?.kind === "disabled" ? issue.installationId : undefined,
  );
  const action = enable ?? failure?.retry;
  const message =
    issue && issue.kind !== "checking"
      ? RECOVERY_MESSAGES[issue.kind]
      : "workspace.view.unavailable.title";
  return (
    <div {...stylex.props(styles.recovery)}>
      <EmptyState
        align="start"
        title={t(message)}
        sub={
          (error || failure) && (
            <>
              {error && <span role="alert">{error}</span>}
              {failure && <FailureDetails diagnostics={failure.reason} />}
            </>
          )
        }
        action={
          (issue || onClose) && (
            <div {...stylex.props(styles.actions)}>
              {action ? (
                <Button
                  onClick={(event) => {
                    handoffFocus(event.currentTarget, panel.current);
                    action();
                  }}
                  variant="tertiary"
                  size="sm"
                  isPending={enable !== undefined && pending}
                >
                  {t(enable ? "workspace.view.enablePlugin" : "common.retry")}
                </Button>
              ) : issue ? (
                <Button
                  onClick={(event) =>
                    openWorkspaceSettingsPane(
                      workspace,
                      PLUGINS_PANE,
                      event.currentTarget,
                      issue.settingsTarget,
                    )
                  }
                  variant="tertiary"
                  size="sm"
                >
                  {t(
                    issue.settingsTarget
                      ? "workspace.view.showPlugin"
                      : "workspace.view.managePlugins",
                  )}
                </Button>
              ) : null}
              {onClose && (
                <Button size="sm" variant="ghost" onClick={(event) => onClose(event.currentTarget)}>
                  {t("workspace.view.closePanel")}
                </Button>
              )}
            </div>
          )
        }
      />
    </div>
  );
}

function UnavailableWorkspaceView({
  issue,
  presentation,
  onClose,
  panel,
  waiting,
}: Pick<Props, "issue" | "presentation" | "onClose"> & {
  panel: RefObject<HTMLDivElement | null>;
  waiting: ReactNode;
}) {
  const t = useT();
  const { endpoint } = useRuntime();
  const service = useRuntimeServiceStatus();
  const { phase } = service;
  if (phase !== "reconnecting" && phase !== "unavailable") {
    if (issue?.kind === "checking") return waiting;
    return <WorkspaceViewRecovery issue={issue} panel={panel} onClose={onClose} />;
  }
  if (presentation === "main") {
    return (
      <div {...stylex.props(readingColumn.box, readingColumn.gutter, paneStyles.pendingConnection)}>
        <RuntimeConnectionNotice />
      </div>
    );
  }
  return (
    <p {...stylex.props(type.uiSm, styles.dockConnection)}>
      {t(
        runtimeTokenProblem(service, endpoint.hasRuntimeAccessToken()) ??
          (phase === "reconnecting"
            ? "runtime.connection.reconnecting"
            : "runtime.connection.unavailable"),
      )}
    </p>
  );
}

export function WorkspaceViewBody({
  viewId,
  component: Body,
  issue,
  title,
  presentation,
  insetFocusEdge = true,
  onClose,
  ref,
}: Props) {
  const t = useT();
  const scroll = useScrollReach().props;
  const element = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  const store = useRuntimeGeneration()?.storeNamespace;
  useLayoutEffect(() => {
    if (visible && store && element.current) restoreWorkspaceViewFocus(element.current, viewId, store);
  }, [visible, store, viewId]);
  useFieldVisibility(element);
  const scrollRef = scroll.ref;
  const attach = useCallback(
    (node: HTMLDivElement | null) => {
      element.current = node;
      return scrollRef(node);
    },
    [scrollRef],
  );
  useImperativeHandle(ref, () => element.current!, []);
  const waiting = (
    <div data-surface-pending="" {...stylex.props(styles.pending)}>
      <SkeletonList count={6} label={t("common.loading")} />
    </div>
  );
  return (
    <AgentDockPanel
      value={viewId}
      presentation={presentation}
      aria-label={presentation === "dock" ? undefined : title}
      {...scroll}
      ref={attach}
      tabIndex={presentation === "dock" ? 0 : (scroll.tabIndex ?? -1)}
      data-focus-inset=""
      data-slot="workspace-view-body"
      {...{ [workspaceViewAttribute]: viewId }}
      {...stylex.props(styles.viewport, insetFocusEdge && styles.insetFocusEdge)}
    >
      {Body ? (
        <PluginBoundary plugin={`workspace:${viewId}`} label={title}>
          <Waiting value={waiting}>
            <Body />
          </Waiting>
        </PluginBoundary>
      ) : (
        <UnavailableWorkspaceView
          issue={issue}
          presentation={presentation}
          onClose={onClose}
          panel={element}
          waiting={waiting}
        />
      )}
    </AgentDockPanel>
  );
}
