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
import type { Plan } from "@flame/runtime-client/wire";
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
    plan?: Plan | null;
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
      void track(async () => {
        const {
          card: { session },
          current,
        } = await runtime.sessions.get(asSessionId(sessionId), reading);
        return runtime.plans.get(
          {
            sessionId: session.id,
            historyId: session.historyId,
            version: current.plan?.version,
          },
          reading,
        );
      }).then(
        (plan) => {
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
        { topics: [{ name: "plan", sessionId }] },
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
        <Popover.Content placement="top start" aria-label={t("title")}>
          <Popover.Dialog>
            <ScrollRegion
              label={complete}
              data-slot="active-plan-reader"
              style={{
                width: "min(24rem, var(--available-width) - 2rem)",
                maxHeight: "min(20rem, var(--available-height) - 2rem)",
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
                  gap: "0.75rem",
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
                      color:
                        step.status === "completed"
                          ? "var(--muted)"
                          : undefined,
                      fontWeight: index === current ? 500 : 400,
                      gap: "0.5rem",
                    }}
                  >
                    <span
                      role="img"
                      aria-label={t(step.status)}
                      style={{
                        display: "grid",
                        placeItems: "center",
                        height: "1lh",
                        flexShrink: 0,
                        color:
                          index === current
                            ? "var(--accent-soft-foreground)"
                            : "var(--muted)",
                      }}
                    >
                      <Icon glyph={marks[step.status]} size="md" />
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
