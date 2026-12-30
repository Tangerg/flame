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
import { FailureDetails } from "@/ui/index";
import { Waiting } from "@/ui/deferred";
import {
  Button,
  EmptyState,
  handoffFocus,
  useContentVisible,
  useFieldVisibility,
  useScrollReach,
  SkeletonList,
} from "@flame/ui";
import { type MessageKey, useT } from "@/lib/i18n/index";
import { useStartupHold } from "@/lib/startup";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { useRuntimeProcess } from "@/features/connection/public/runtime";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import { AgentDockPanel } from "@/ui/agent/context-dock";
import { type InstalledViewIssue, useEnableViewPlugin } from "@/features/plugins/public/views";
import { PLUGINS_PANE } from "@/features/settings/public/paneIDs";
import { openWorkspaceSettingsPane } from "@/features/workspace/public/navigation";
import { useWorkspace } from "@/features/workspace/public/workspace";
import {
  restoreWorkspaceViewFocus,
  workspaceViewAttribute,
} from "@/features/workspace/public/viewReloadFocus";
import { edge, layout } from "@flame/ui/tokens.stylex";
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
  recovery: { paddingInline: layout.compactGutter },
  actions: { display: "flex", flexWrap: "wrap", gap: layout.contentGap },
});

const RECOVERY_MESSAGES = {
  disabled: "workspace.view.unavailable.disabled",
  uninstalled: "workspace.view.unavailable.uninstalled",
  removed: "workspace.view.unavailable.removed",
  unverified: "plugins.problem.files",
  failed: "plugins.view.failed",
} satisfies Record<Exclude<InstalledViewIssue["kind"], "checking">, MessageKey>;

function ViewLoading({ main }: { main: boolean }) {
  // An opening window waits for the view that fills it. The Dock fills in beside a conversation.
  useStartupHold(main);
  return (
    <div data-surface-pending="" {...stylex.props(styles.pending)}>
      <SkeletonList count={6} label={useT()("common.loading")} />
    </div>
  );
}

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
  onClose,
  panel,
  waiting,
}: Pick<Props, "issue" | "onClose"> & {
  panel: RefObject<HTMLDivElement | null>;
  waiting: ReactNode;
}) {
  // While the Runtime is away nobody can say what became of the view.
  const reachable = useRuntimeCommandsAvailable();
  if (!reachable || issue?.kind === "checking") return waiting;
  return <WorkspaceViewRecovery issue={issue} panel={panel} onClose={onClose} />;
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
  const scroll = useScrollReach().props;
  const element = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  const store = useRuntimeProcess()?.storeNamespace;
  useLayoutEffect(() => {
    if (visible && store && element.current) {
      restoreWorkspaceViewFocus(element.current, viewId, store);
    }
  }, [visible, store, viewId]);
  useFieldVisibility(element);
  const scrollRef = visible && presentation !== "dock" ? scroll.ref : undefined;
  const attach = useCallback(
    (node: HTMLDivElement | null) => {
      element.current = node;
      return scrollRef?.(node);
    },
    [scrollRef],
  );
  useImperativeHandle(ref, () => element.current!, []);
  const waiting = <ViewLoading main={presentation === "main"} />;
  return (
    <AgentDockPanel
      value={viewId}
      presentation={presentation}
      aria-label={presentation === "dock" ? undefined : title}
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
          onClose={onClose}
          panel={element}
          waiting={waiting}
        />
      )}
    </AgentDockPanel>
  );
}
