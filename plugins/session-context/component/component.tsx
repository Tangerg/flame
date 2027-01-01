import { useEffect, useEffectEvent, useRef, useTransition } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  CommandStatus,
  type ComposerSlashInvocation,
  mutationSettlementIsUnknown,
  problemText,
  type SessionComponentContext,
  type SessionComponentProps,
  SnapshotStatus,
  type Translate,
  useContextState,
  useRuntimeSnapshot,
  useTranslator,
} from "@flame/component-sdk";
import { asSessionId, type MutationPromise } from "@flame/runtime-client";
import type {
  CompactionStarted,
  ContextKind,
} from "@flame/runtime-client/wire";
import { Button, CapacityButton, Input, Table, vocab } from "@flame/ui";
import { de } from "./locales/de";
import { en } from "./locales/en";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { de, en, es, fr, ja, ko, zh, "zh-TW": zhTW };

// A context with plenty of room is nothing to think about.
const WORTH_SHOWING = 0.5;
const CONVERSATION: readonly ContextKind[] = [
  "references",
  "messages",
  "replies",
  "toolResults",
];

/** How full the context is, what fills it, and the command that compacts it. */
export function ContextUsage({ context, locale }: SessionComponentProps) {
  const { registerComposerSlashCommand } = context;
  const t = useTranslator(catalogs, locale);
  const reading = useContextReading(context);
  // It has its place until the panel has closed, however little the context holds by then.
  const [panel, setPanel] = useContextState<"open" | "closing">(context);
  const [direction = "", setDirection] = useContextState<string>(context);
  const [refusal, setRefusal] = useContextState<unknown>(context);
  const [sending, startSending] = useTransition();
  const field = useRef<HTMLInputElement>(null);
  const returnToComposer = useRef<(() => void) | null>(null);
  const compaction = useCompaction(context, t, () => {
    setDirection(undefined);
    setPanel((current) => current && "closing");
  });

  function openFromComposer() {
    const origin = document.activeElement;
    returnToComposer.current =
      (origin instanceof HTMLElement && context.captureFocusReturn?.(origin)) ||
      null;
    setPanel("open");
  }
  function attempt(command: () => Promise<unknown>) {
    setRefusal(undefined);
    startSending(async () => {
      await command().catch(setRefusal);
    });
  }

  // What a command cannot take stays in the composer.
  const show = useEffectEvent(
    ({ args, hasAttachments, accept }: ComposerSlashInvocation) => {
      if (!reading.value && reading.error) {
        throw reading.error;
      }
      if (!args && !hasAttachments) {
        accept();
      }
      openFromComposer();
    },
  );
  const compact = useEffectEvent(
    async ({ args, hasAttachments, accept }: ComposerSlashInvocation) => {
      if (hasAttachments) {
        throw new Error(t("attachments"));
      }
      const answered = await compaction.start(args);
      accept();
      if (!answered) {
        setDirection(args);
        openFromComposer();
      }
    },
  );
  useEffect(() => {
    const registrations = [
      registerComposerSlashCommand({
        command: "/context",
        description: t("command.context"),
        run: (invocation) => show(invocation),
      }),
      registerComposerSlashCommand({
        command: "/compact",
        description: t("command.compact"),
        run: (invocation) => compact(invocation),
      }),
    ];
    return () => {
      for (const unregister of registrations) {
        unregister();
      }
    };
  }, [registerComposerSlashCommand, t]);

  if (!reading.value) {
    return null;
  }
  const { parts, used, window, compactsAt, mayStart } = reading.value;
  const whole = window ?? compactsAt;
  if (!panel && (!whole || used / whole < WORTH_SHOWING)) {
    return null;
  }
  const estimate = new Intl.NumberFormat(locale, {
    maximumSignificantDigits: 3,
  });
  const { unanswered } = compaction;
  const ready = mayStart && !unanswered;
  return (
    <CapacityButton
      label={t("label")}
      value={used}
      max={whole}
      turnsAt={window && compactsAt}
      locale={locale}
      detail={
        <>
          <div>
            {window
              ? t("used", {
                  used: estimate.format(used),
                  window: new Intl.NumberFormat(locale).format(window),
                })
              : t("used.unbounded", { used: estimate.format(used) })}
          </div>
          {compactsAt && (
            <div>{t("automatic", { limit: estimate.format(compactsAt) })}</div>
          )}
        </>
      }
      open={panel === "open"}
      onOpenChange={(open) => setPanel(open ? "open" : "closing")}
      onOpenChangeComplete={(open) => {
        if (!open) {
          setPanel(undefined);
          setRefusal(undefined);
        }
      }}
      finalFocus={() => {
        const restore = returnToComposer.current;
        returnToComposer.current = null;
        restore?.();
        return !restore;
      }}
    >
      <SnapshotStatus snapshot={reading} t={t} />
      {parts.length > 0 && (
        <Table label={t("parts")}>
          <Table.Body>
            {parts.map((part) => (
              <Table.Row key={part.kind}>
                <Table.RowHeader fluid bar={part.tokens / parts[0]!.tokens}>
                  {t(`part.${part.kind}`)}
                </Table.RowHeader>
                <Table.Cell numeric>{estimate.format(part.tokens)}</Table.Cell>
              </Table.Row>
            ))}
          </Table.Body>
        </Table>
      )}
      {parts.some(({ kind }) => CONVERSATION.includes(kind)) && (
        <form
          onSubmit={(event) => {
            event.preventDefault();
            attempt(() => compaction.start(direction));
          }}
          {...stylex.props(vocab.line)}
        >
          <Input
            ref={field}
            aria-label={t("direction")}
            placeholder={t("direction")}
            value={direction}
            onChange={(event) => setDirection(event.target.value)}
            disabled={!ready}
            {...stylex.props(vocab.fill)}
          />
          <Button
            type="submit"
            variant="tertiary"
            isPending={sending}
            disabled={!ready}
          >
            {t("compact")}
          </Button>
        </form>
      )}
      <CommandStatus
        command={{
          error: unanswered?.error ?? refusal,
          unanswered: !!unanswered,
          checking: sending,
          check: () => attempt(compaction.check),
        }}
        finalFocus={field}
        t={t}
      />
    </CapacityButton>
  );
}

function useContextReading(context: SessionComponentContext) {
  const { runtime } = context;
  const sessionId = asSessionId(context.sessionId);
  return useRuntimeSnapshot(
    context,
    [
      { name: "sessions", sessionId },
      { name: "trajectory", sessionId },
    ],
    async (signal) => {
      const [measured, { current }] = await Promise.all([
        runtime.sessions.context(sessionId, signal),
        runtime.sessions.get(sessionId, signal),
      ]);
      const parts = measured.parts
        .map(({ kind, tokens }) => ({ kind, tokens: Number(tokens) }))
        .filter(({ tokens }) => tokens > 0)
        .sort((a, b) => b.tokens - a.tokens);
      return {
        parts,
        used: parts.reduce((sum, { tokens }) => sum + tokens, 0),
        window: measured.window ? Number(measured.window) : undefined,
        compactsAt: measured.compactsAt
          ? Number(measured.compactsAt)
          : undefined,
        mayStart: current.start.condition !== undefined,
      };
    },
  );
}

interface Unanswered {
  error: unknown;
  answer: MutationPromise<CompactionStarted>;
}

function useCompaction(
  context: SessionComponentContext,
  t: Translate,
  started: () => void,
) {
  const { runtime, signal } = context;
  const sessionId = asSessionId(context.sessionId);
  const [unanswered, setUnanswered] = useContextState<Unanswered>(context);

  async function settle(
    answer: MutationPromise<CompactionStarted>,
    reply = answer,
  ) {
    try {
      await reply;
    } catch (error) {
      const unknown = mutationSettlementIsUnknown(error);
      setUnanswered(unknown ? { error, answer } : undefined);
      if (unknown) return false;
      throw error;
    }
    setUnanswered(undefined);
    started();
    return true;
  }
  return {
    unanswered,
    /** Rejects when the Runtime refuses, and resolves to whether it answered. */
    async start(direction: string) {
      const { card, current } = await runtime.sessions.get(sessionId, signal);
      const { condition, reason } = current.start;
      if (condition === undefined) {
        throw new Error(problemText({ code: reason!, message: reason! }, t));
      }
      return settle(
        context.track(() =>
          runtime.sessions.compact({
            sessionId,
            historyId: card.session.historyId,
            condition,
            direction: direction.trim() || undefined,
          }),
        ),
      );
    },
    async check() {
      if (!unanswered) return;
      const { answer } = unanswered;
      await settle(
        answer,
        context.track(() => answer.retry({ signal })),
      );
    },
  };
}
