import { prettyJSON } from "@frame/sdk/json";
import * as stylex from "@stylexjs/stylex";
import { Component, createRef, useState, type ReactNode } from "react";
import { StreamPacer, useStreamReveal } from "@/ui/atoms/stream-reveal";
import {
  builtinToolName,
  settledApproval,
  toolFileChanges,
} from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { AttachedRows } from "@/features/chat/message/ui/MessageAttachments";
import { useToolSource } from "@/features/plugins/public/tools";
import { CodeArtifact, useContentVisible } from "@/ui/index";
import { originalFileProposal } from "./FileProposal";
import { Disclosure, vocab, isConcealed } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import {
  toolInspectorModel,
  type ToolInspectorBody,
} from "@/features/chat/tools/application/toolInspectorModel";
import { radius, space, type as typeStep } from "@flame/ui/tokens.stylex";

const ti = stylex.create({
  body: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    minWidth: 0,
    paddingTop: space.s0_5,
  },
  result: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    minWidth: 0,
    borderRadius: radius.lg,
  },
  empty: { margin: 0 },
  notice: {
    display: "inline-flex",
    flexWrap: "wrap",
    columnGap: space.s2,
    overflowWrap: "anywhere",
    textAlign: "start",
  },
  reason: { margin: 0, whiteSpace: "pre-wrap", overflowWrap: "anywhere" },
});

function ToolSource({
  body,
  running,
  label,
  copyable = false,
}: {
  body: ToolInspectorBody;
  running: boolean;
  label: string;
  copyable?: boolean;
}) {
  const [pacer] = useState(() => new StreamPacer(body.text, running));
  const view = useStreamReveal(body.text, running, "letter", pacer);
  const active = running || view.text !== body.text || view.arrivals.length > 0;
  return (
    <CodeArtifact
      lang={body.isJson ? "json" : "text"}
      code={view.text}
      scrollLabel={label}
      stream={active ? { view, offset: 0 } : undefined}
      copyable={copyable}
    />
  );
}

function UnconfirmedTool({ tool, children }: { tool: ToolCall; children: ReactNode }) {
  const t = useT();
  const source = useToolSource();
  const origin = tool.source && source(tool.source);
  const details = t("agent.runOutcome.details");
  const summary = (
    <span {...stylex.props(ti.notice, typeStep.uiSm, vocab.ink)}>
      {origin && <bdi {...stylex.props(vocab.strong)}>{origin}</bdi>}
      <span>{t("toolInspector.unconfirmed")}</span>
    </span>
  );
  if (!tool.reason && !children) return summary;
  return (
    <Disclosure
      summary={
        <>
          {summary}
          {details}
        </>
      }
    >
      <div {...stylex.props(ti.body, typeStep.uiSm)}>
        {tool.reason && (
          <p data-copyable="" {...stylex.props(ti.reason, vocab.muted)}>
            {tool.reason}
          </p>
        )}
        {children}
      </div>
    </Disclosure>
  );
}

interface ToolResultLayoutProps {
  tool: ToolCall;
  label: string;
  visible: boolean;
  children: ReactNode;
}

export class ToolResultLayout extends Component<
  ToolResultLayoutProps,
  unknown,
  HTMLElement | null
> {
  private readonly root = createRef<HTMLDivElement>();

  // Capture before a result renderer can remove its focused reader or control.
  override getSnapshotBeforeUpdate(previous: ToolResultLayoutProps): HTMLElement | null {
    const { tool, visible } = this.props;
    const root = this.root.current;
    const active = root?.ownerDocument.activeElement;
    return visible &&
      previous.visible &&
      tool.runId === previous.tool.runId &&
      tool.id === previous.tool.id &&
      active instanceof HTMLElement &&
      root?.contains(active)
      ? active
      : null;
  }

  override componentDidUpdate(
    _previous: ToolResultLayoutProps,
    _state: unknown,
    source: HTMLElement | null,
  ) {
    const root = this.root.current;
    if (
      source &&
      !source.isConnected &&
      root?.isConnected &&
      this.props.visible &&
      !isConcealed(root) &&
      root.ownerDocument.activeElement === root.ownerDocument.body
    ) {
      root.focus({ preventScroll: true });
    }
  }

  override render() {
    return (
      <div
        ref={this.root}
        role="group"
        aria-label={this.props.label}
        tabIndex={-1}
        data-focus-inset
        {...stylex.props(ti.result)}
      >
        {this.props.children}
      </div>
    );
  }
}

export function ToolInspector({
  tool,
  preview,
  children,
  collapseResult = false,
}: {
  tool: ToolCall;
  preview?: ReactNode;
  collapseResult?: boolean;
  children?: (fallback: ReactNode) => ReactNode;
}) {
  const t = useT();
  const visible = useContentVisible();
  const unconfirmed = tool.status === "unknown";
  const edited = settledApproval(tool) === "edited";
  if (preview && !unconfirmed && !edited) return preview;

  const model = toolInspectorModel(tool);
  const hasResult = model.result.text !== "";
  const resultLabel = t("toolInspector.result");
  const running = tool.status === "running";
  const showArguments =
    (edited || builtinToolName(tool) === undefined || tool.status !== "ok") &&
    model.args.text !== "";
  const original =
    tool.editedArgs && preview && originalFileProposal(builtinToolName(tool), tool.args, t);
  const argumentsLabel = t(
    original
      ? "approval.args.original"
      : edited
        ? "toolInspector.originalArguments"
        : "toolInspector.arguments",
  );
  const args =
    original ||
    (showArguments && (
      <ToolSource
        body={model.args}
        running={running}
        label={argumentsLabel}
        copyable={unconfirmed}
      />
    ));
  const approvedLabel = t("toolInspector.approvedArguments");
  const approved = tool.editedArgs &&
    (!preview || toolFileChanges(tool).some((file) => !file.patch)) && (
      <Disclosure summary={approvedLabel}>
        <ToolSource
          body={{ text: prettyJSON(tool.editedArgs), isJson: true }}
          running={false}
          label={approvedLabel}
          copyable
        />
      </Disclosure>
    );
  const result = (
    <>
      {hasResult && (
        <ToolSource body={model.result} running={running} label={resultLabel} copyable />
      )}
      {model.emptyResult && (
        <p {...stylex.props(ti.empty, vocab.faint, typeStep.uiSm)}>{t(model.emptyResult)}</p>
      )}
    </>
  );

  const attachments = tool.attachments?.map((block, index) => ({ id: String(index), block }));
  const resultPanel =
    preview ??
    ((hasResult || model.emptyResult || attachments || children !== undefined) && (
      <ToolResultLayout tool={tool} label={resultLabel} visible={visible}>
        {children ? children(result) : result}
        {attachments && <AttachedRows items={attachments} />}
      </ToolResultLayout>
    ));
  if (unconfirmed)
    return (
      <>
        <UnconfirmedTool tool={tool}>{args}</UnconfirmedTool>
        {approved}
        {resultPanel}
      </>
    );
  if (!resultPanel && !args && !approved) return null;

  return (
    <div {...stylex.props(ti.body, typeStep.uiMd)}>
      {collapseResult && resultPanel ? (
        <Disclosure summary={resultLabel}>{resultPanel}</Disclosure>
      ) : (
        resultPanel
      )}
      {approved}
      {args && (
        <Disclosure
          summary={argumentsLabel}
          defaultOpen={!edited && !hasResult && !tool.readWithoutLines && children === undefined}
        >
          {args}
        </Disclosure>
      )}
    </div>
  );
}
