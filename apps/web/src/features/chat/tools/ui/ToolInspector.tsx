import * as stylex from "@stylexjs/stylex";
import { Component, createRef, useState, type ReactNode } from "react";
import { StreamPacer, useStreamReveal } from "@/ui/atoms/stream-reveal";
import { builtinToolName, settledApproval } from "@/features/agent/public/messagePresentation";
import { type ToolCall } from "@/features/agent/public/sessionView";
import { CodeArtifact, useContentVisible } from "@/ui/index";
import { ButtonPrimitive, Disclosure, vocab, isConcealed } from "@flame/ui";
import { Icon } from "@/ui/icons/index";
import { chevron } from "@/ui/atoms/chevron";
import { useT } from "@/lib/i18n/index";
import {
  toolInspectorModel,
  type ToolInspectorBody,
} from "@/features/chat/tools/application/toolInspectorModel";
import { color, motion, radius, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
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
  trigger: {
    display: "inline-flex",
    alignItems: "center",
    gap: space.s1,
    paddingBlock: space.s0_5,
    fontWeight: weight.regular,
    color: { default: color.muted, ":hover": color.foreground },
    transitionProperty: "color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  indicator: { display: "flex", color: color.foregroundFaint },
  section: { paddingBlockStart: space.s1 },
});

function InspectorSection({
  label,
  defaultOpen = false,
  children,
}: {
  label: string;
  defaultOpen?: boolean;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(defaultOpen);
  return (
    <Disclosure open={open} onOpenChange={setOpen}>
      <Disclosure.Heading>
        <Disclosure.Trigger
          render={<ButtonPrimitive />}
          type="button"
          className={stylex.props(ti.trigger, typeStep.uiSm).className}
        >
          {label}
          <span {...stylex.props(chevron.base, ti.indicator, !open && chevron.shut)}>
            <Icon name="chevron-down" size="xs" />
          </span>
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <div {...stylex.props(ti.section)}>{children}</div>
      </Disclosure.Content>
    </Disclosure>
  );
}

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
  const resultLabel = t("toolInspector.result");
  const running = tool.status === "running";
  const edited = settledApproval(tool) === "edited";
  const showArguments = edited || builtinToolName(tool) === undefined || tool.status !== "ok";
  const argumentsLabel = t(edited ? "toolInspector.originalArguments" : "toolInspector.arguments");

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

  const resultPanel = (hasResult || model.emptyResult || children !== undefined) && (
    <ToolResultLayout tool={tool} label={resultLabel} visible={visible}>
      {children ? children(result) : result}
    </ToolResultLayout>
  );

  return (
    <div {...stylex.props(ti.body, typeStep.uiMd)}>
      {collapseResult && resultPanel ? (
        <InspectorSection label={resultLabel}>{resultPanel}</InspectorSection>
      ) : (
        resultPanel
      )}
      {showArguments && model.args.text && (
        <InspectorSection
          label={argumentsLabel}
          defaultOpen={!edited && !hasResult && !tool.readWithoutLines && children === undefined}
        >
          <ToolSource body={model.args} running={running} label={argumentsLabel} />
        </InspectorSection>
      )}
    </div>
  );
}
