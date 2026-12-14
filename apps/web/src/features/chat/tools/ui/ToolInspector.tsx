import * as stylex from "@stylexjs/stylex";
import { Component, createRef, useState, type ReactNode } from "react";
import { StreamPacer, useStreamReveal } from "@/ui/atoms/stream-reveal";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { CodeArtifact, useContentVisible } from "@/ui/index";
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
  result: { minWidth: 0, borderRadius: radius.lg },
  empty: { margin: 0 },
});

function ToolSource({
  body,
  running,
  args,
}: {
  body: ToolInspectorBody;
  running: boolean;
  args?: boolean;
}) {
  const t = useT();
  const [pacer] = useState(() => new StreamPacer(body.text, running));
  const view = useStreamReveal(body.text, running, "letter", pacer);
  const active = running || view.text !== body.text || view.arrivals.length > 0;
  return (
    <CodeArtifact
      lang={body.isJson ? "json" : "text"}
      code={view.text}
      scrollLabel={t(args ? "toolInspector.arguments" : "toolInspector.result")}
      stream={active ? { view, offset: 0 } : undefined}
      copyable={!args}
    />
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
  children,
  collapseResult = false,
}: {
  tool: ToolCall;
  collapseResult?: boolean;
  children?: (fallback: ReactNode) => ReactNode;
}) {
  const t = useT();
  const visible = useContentVisible();
  const model = toolInspectorModel(tool);
  const hasResult = model.result.text !== "";

  const result = (
    <>
      {hasResult && <ToolSource body={model.result} running={tool.status === "running"} />}
      {model.emptyResult && (
        <p {...stylex.props(ti.empty, vocab.faint, typeStep.uiSm)}>{t(model.emptyResult)}</p>
      )}
    </>
  );

  const resultPanel = (hasResult || model.emptyResult || children !== undefined) && (
    <ToolResultLayout tool={tool} label={t("toolInspector.result")} visible={visible}>
      {children ? children(result) : result}
    </ToolResultLayout>
  );

  return (
    <div {...stylex.props(ti.body)}>
      {collapseResult && resultPanel ? (
        <Disclosure>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("toolInspector.result")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>{resultPanel}</Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      ) : (
        resultPanel
      )}
      {model.args.text && (
        <Disclosure defaultOpen={!hasResult && !tool.readWithoutLines && children === undefined}>
          <Disclosure.Heading>
            <Disclosure.Trigger>
              {t("toolInspector.arguments")}
              <Disclosure.Indicator />
            </Disclosure.Trigger>
          </Disclosure.Heading>
          <Disclosure.Content>
            <Disclosure.Body>
              <ToolSource body={model.args} running={tool.status === "running"} args />
            </Disclosure.Body>
          </Disclosure.Content>
        </Disclosure>
      )}
    </div>
  );
}
