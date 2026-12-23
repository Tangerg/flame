import { ChevronUp, CircleCheck, ListChecks } from "@flame/icons/react";
import { useEffect, useRef, type Ref } from "react";
import {
  type ComposerStatusInput,
  type SessionComponentProps,
  type ToolResultComponentProps,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import {
  Button,
  Icon,
  Metadata,
  Popover,
  RecordBody,
  ScrollFrame,
  Steps,
} from "@flame/ui";
import { de } from "./locales/de";
import { en } from "./locales/en";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { de, en, es, fr, ja, ko, zh, "zh-TW": zhTW };

type Plan = ComposerStatusInput["steps"];
// Most of the popup's padding belongs to the scroll area, which keeps its focus ring
// and scrollbar clear of the text.
const popup = { padding: "0.375rem" };
const reader = {
  width: "min(24rem, var(--available-width) - 0.75rem)",
  maxHeight: "min(21rem, var(--available-height) - 0.75rem)",
  padding: "0.625rem",
};

export function PlanProgress({
  input,
  locale,
}: SessionComponentProps<ComposerStatusInput>) {
  const t = useTranslator(catalogs, locale);
  const viewport = useRef<HTMLDivElement>(null);
  const steps = input?.steps;
  if (!steps?.length) return null;
  const done = steps.filter((step) => step.status === "completed").length;
  const active = steps.findIndex((step) => step.status === "in_progress");
  const current =
    active < 0 ? steps.findIndex((step) => step.status === "pending") : active;
  const complete = t("complete", { done, total: steps.length });
  const status =
    current < 0
      ? complete
      : t("progress", { current: current + 1, total: steps.length });
  const description = steps[current]?.description.trim();

  return (
    <div data-slot="active-plan-surface" style={{ padding: "0.25rem" }}>
      <Popover>
        <Button
          variant="ghost"
          size="sm"
          fullWidth
          style={{
            minInlineSize: 0,
            minHeight: "2rem",
            paddingInline: "0.5rem",
            justifyContent: "flex-start",
            gap: "0.5rem",
            fontWeight: 400,
          }}
          aria-label={description ? `${description} — ${status}` : status}
        >
          <Icon
            glyph={current < 0 ? CircleCheck : ListChecks}
            size="md"
            style={{ color: "var(--muted)", marginInline: 0 }}
          />
          <span
            style={{
              minInlineSize: 0,
              overflow: "hidden",
              textOverflow: "ellipsis",
              whiteSpace: "nowrap",
            }}
          >
            {description || status}
          </span>
          {description && (
            <bdi
              aria-hidden="true"
              style={{
                flexShrink: 0,
                fontVariantNumeric: "tabular-nums",
                color: "var(--muted)",
                fontSize: "var(--fs-ui-sm)",
              }}
            >
              {current + 1}/{steps.length}
            </bdi>
          )}
          <Icon
            glyph={ChevronUp}
            size="xs"
            style={{
              marginInlineStart: "auto",
              marginInlineEnd:
                "calc((var(--control-height-md) - var(--icon-xs)) / 2)",
              color: "var(--muted)",
            }}
          />
        </Button>
        <Popover.Content
          placement="top start"
          aria-label={t("title")}
          initialFocus={viewport}
        >
          <Popover.Dialog style={popup}>
            <PlanReader
              ref={viewport}
              label={complete}
              steps={steps}
              current={current}
              t={t}
            />
          </Popover.Dialog>
        </Popover.Content>
      </Popover>
    </div>
  );
}

function PlanReader({
  ref,
  label,
  steps,
  current,
  t,
}: {
  ref: Ref<HTMLDivElement>;
  label: string;
  steps: Plan;
  current: number;
  t: Translate;
}) {
  const list = useRef<HTMLOListElement>(null);
  const opened = useRef(current);
  useEffect(() => {
    // The popup takes its height once placed, so a long plan can scroll only then.
    const frame = requestAnimationFrame(() => {
      const step = list.current?.children[opened.current];
      step?.scrollIntoView({ block: "center" });
    });
    return () => cancelAnimationFrame(frame);
  }, []);
  return (
    <ScrollFrame
      ref={ref}
      role="region"
      aria-label={label}
      data-slot="active-plan-reader"
      style={reader}
    >
      <PlanSteps ref={list} steps={steps} t={t} />
    </ScrollFrame>
  );
}

function PlanSteps({
  steps,
  t,
  ref,
}: {
  steps: Plan;
  t: Translate;
  ref?: Ref<HTMLOListElement>;
}) {
  return (
    <Steps ref={ref}>
      {steps.map(({ description, status }, index) => (
        <Steps.Item key={index} status={status} label={t(status)}>
          {description}
        </Steps.Item>
      ))}
    </Steps>
  );
}

export function PlanUpdate({ context, locale }: ToolResultComponentProps) {
  const t = useTranslator(catalogs, locale);
  const { args, result, status } = context.toolResult;
  // A refused proposal never became the plan, so only its refusal is shown.
  if (status !== "ok") return <RecordBody>{result}</RecordBody>;
  const { steps } = JSON.parse(args) as { steps: Plan };
  return steps.length ? (
    <PlanSteps steps={steps} t={t} />
  ) : (
    <Metadata>{t("cleared")}</Metadata>
  );
}
