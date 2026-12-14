import {
  ChevronUp,
  Circle,
  CircleCheck,
  CircleDot,
  ListChecks,
} from "@flame/icons/react";
import { useEffect } from "react";
import {
  failureText,
  type PluginComponentProps,
  useContextState,
  useTranslator,
  watchRuntimeTopics,
} from "@flame/component-sdk";
import { asSessionId } from "@flame/runtime-client";
import type { PlanState } from "@flame/runtime-client/wire";
import { Button, Icon, Popover, ProgressBar, ScrollRegion } from "@flame/ui";
import { de } from "./locales/de";
import { en } from "./locales/en";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { de, en, es, fr, ja, ko, zh, "zh-TW": zhTW };
const marks = {
  completed: CircleCheck,
  in_progress: CircleDot,
  pending: Circle,
} as const;

export function PlanProgress({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const { runtime, sessionId, signal, track } = context;
  const [state, setState] = useContextState<{
    plan?: PlanState;
    error?: unknown;
  }>(context);

  useEffect(() => {
    if (!sessionId) return;
    const lifetime = new AbortController();
    const observing = AbortSignal.any([signal, lifetime.signal]);
    let previousRead: AbortController | undefined;
    const refresh = () => {
      previousRead?.abort();
      const request = new AbortController();
      previousRead = request;
      const reading = AbortSignal.any([observing, request.signal]);
      void track(() => runtime.plan.get(asSessionId(sessionId), reading)).then(
        ({ state: plan }) => {
          if (!reading.aborted) setState({ plan });
        },
        (error: unknown) => {
          if (!reading.aborted) setState({ error });
        },
      );
    };
    void track(() =>
      watchRuntimeTopics(
        runtime,
        { topics: ["plan.changed"] },
        observing,
        refresh,
      ),
    ).catch((error: unknown) => {
      if (!observing.aborted) setState({ error });
    });
    return () => lifetime.abort();
  }, [runtime, sessionId, signal, track, setState]);

  if (state?.error)
    return <p role="alert">{failureText(state.error, t("title"))}</p>;
  const steps = state?.plan?.steps;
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
    <div
      style={{
        display: "flex",
        justifyContent: "flex-start",
        minInlineSize: 0,
        maxInlineSize: "100%",
      }}
      data-slot="active-plan-surface"
    >
      <Popover>
        <Button
          variant="ghost"
          size="sm"
          style={{ minInlineSize: 0 }}
          aria-label={description ? `${description} — ${status}` : undefined}
        >
          <Icon glyph={ListChecks} size="sm" />
          {description ? (
            <>
              <span
                style={{
                  minInlineSize: 0,
                  overflow: "hidden",
                  textOverflow: "ellipsis",
                  whiteSpace: "nowrap",
                }}
              >
                {description}
              </span>
              <span
                aria-hidden="true"
                style={{
                  flexShrink: 0,
                  whiteSpace: "nowrap",
                  fontVariantNumeric: "tabular-nums",
                }}
              >
                ·{" "}
                <bdi>
                  {current + 1}/{steps.length}
                </bdi>
              </span>
            </>
          ) : (
            status
          )}
          <Icon glyph={ChevronUp} size="xs" />
        </Button>
        <Popover.Content placement="top start" aria-label={t("title")}>
          <Popover.Dialog>
            <ScrollRegion
              label={complete}
              data-slot="active-plan-reader"
              style={{
                padding: "0.75rem",
                width: "min(24rem, var(--available-width))",
                maxHeight: "min(20rem, var(--available-height))",
              }}
            >
              <ProgressBar
                value={done}
                aria-label={complete}
                size="sm"
                max={steps.length}
              >
                <ProgressBar.Track>
                  <ProgressBar.Fill />
                </ProgressBar.Track>
              </ProgressBar>
              <ul
                style={{
                  display: "grid",
                  gap: "0.5rem",
                  marginBlockStart: "0.75rem",
                  padding: 0,
                  listStyle: "none",
                }}
              >
                {steps.map((step, index) => (
                  <li
                    key={step.id}
                    aria-current={index === current ? "step" : undefined}
                    style={{
                      display: "flex",
                      alignItems: "start",
                      gap: "0.5rem",
                    }}
                  >
                    <span
                      role="img"
                      aria-label={t(step.status)}
                      style={{ flexShrink: 0 }}
                    >
                      <Icon glyph={marks[step.status]} size="xs" />
                    </span>
                    <span style={{ overflowWrap: "anywhere" }}>
                      {step.description}
                    </span>
                  </li>
                ))}
              </ul>
            </ScrollRegion>
          </Popover.Dialog>
        </Popover.Content>
      </Popover>
    </div>
  );
}
