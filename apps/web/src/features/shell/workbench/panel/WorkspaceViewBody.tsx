import { iconGlyph } from "@/ui/icons/index";
import {
  Suspense,
  useCallback,
  useImperativeHandle,
  useRef,
  type ComponentType,
  type Ref,
} from "react";
import * as stylex from "@stylexjs/stylex";
import { useScrollReach } from "@/ui/atoms/use-scroll-reach";
import { SkeletonList } from "@/ui/index";
import { EmptyState, useFieldVisibility } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { PluginBoundary } from "@/extensions/host/PluginBoundary";
import { readingColumn } from "@/features/chat/public/message/rendering";
import { useRuntime } from "@/features/connection/public/runtime";
import {
  runtimeTokenProblem,
  useRuntimeServiceStatus,
} from "@/features/connection/public/serviceStatus";
import { paneStyles } from "@/features/shell/workbench/panel/ConversationPane";
import { RuntimeConnectionNotice } from "@/features/shell/workbench/panel/RuntimeConnectionNotice";
import { AgentDockPanel } from "@/ui/agent/context-dock";
import { color, edge, layout, type } from "@flame/ui/tokens.stylex";
interface Props {
  viewId: string;
  component?: ComponentType;
  loading?: boolean;
  title: string;
  presentation: "dock" | "main" | "companion";
  insetFocusEdge?: boolean;
  ref?: Ref<HTMLDivElement>;
}

const styles = stylex.create({
  viewport: {
    display: "flex",
    flex: 1,
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    overflowY: "auto",
    overscrollBehavior: "contain",
    userSelect: "text",
  },
  insetFocusEdge: {
    // Clip scrolling content before the reserved inset focus perimeter.
    borderWidth: edge.focusInset,
    borderStyle: "solid",
    borderColor: "transparent",
  },
  dockConnection: {
    margin: 0,
    paddingInline: layout.compactGutter,
    paddingBlock: layout.compactGutter,
    color: color.fgMuted,
  },
});

function UnavailableWorkspaceView({ presentation }: Pick<Props, "presentation">) {
  const t = useT();
  const { endpoint } = useRuntime();
  const service = useRuntimeServiceStatus();
  const { phase } = service;
  if (phase !== "reconnecting" && phase !== "unavailable") {
    return <EmptyState icon={iconGlyph("alert")} title={t("workspace.view.unavailable.title")} />;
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
  loading,
  title,
  presentation,
  insetFocusEdge = true,
  ref,
}: Props) {
  const t = useT();
  const scroll = useScrollReach().props;
  const element = useRef<HTMLDivElement>(null);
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
    <div data-surface-pending="">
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
      {...stylex.props(styles.viewport, insetFocusEdge && styles.insetFocusEdge)}
    >
      <PluginBoundary plugin={`workspace:${viewId}`} label={title}>
        <Suspense fallback={waiting}>
          {Body ? (
            <Body />
          ) : loading ? (
            waiting
          ) : (
            <UnavailableWorkspaceView presentation={presentation} />
          )}
        </Suspense>
      </PluginBoundary>
    </AgentDockPanel>
  );
}
