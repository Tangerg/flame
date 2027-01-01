import { useEffect, useMemo, useState, type ReactNode } from "react";
import {
  failureText,
  OperationFailure,
  ResultCheck,
  settingsAction,
  type Translate,
} from "@flame/component-sdk";
import { Monitor } from "@flame/icons/react";
import {
  bequeathFocus,
  Button,
  Metadata,
  Notice,
  type NoticeAction,
  PanelSection,
  RecordHeading,
  RecordMeta,
  Select,
  type Tone,
} from "@flame/ui";
import { LIMITS } from "../contracts/limits";
import { refusalText } from "./refusal";
import type { Session, Snapshot } from "./types";
import type { View } from "./useComputer";
import type { Command } from "./useCommand";

const DURATIONS = [5, 15, 30, 60].map((minutes) => minutes * 60);

export const formatMinutes = (locale: string, seconds: number) =>
  new Intl.NumberFormat(locale, {
    style: "unit",
    unit: "minute",
    unitDisplay: "long",
  }).format(seconds / 60);

/** The agent can use the computer, or is about to, or its last use is ending. */
export const isControlled = (session: Session | undefined) =>
  session !== undefined &&
  session.state !== "closed" &&
  session.state !== "faulted";

export function CommandNotice({
  command: { error, unanswered, running, check },
  finalFocus,
  failed,
  t,
}: {
  command: Command;
  finalFocus?: NoticeAction["finalFocus"];
  /** What did not come about. */
  failed: string;
  t: Translate;
}) {
  if (error === undefined) return null;
  return unanswered ? (
    <ResultCheck
      error={error}
      unconfirmed={t("command.unanswered")}
      check={check}
      checking={running}
      finalFocus={finalFocus}
      t={t}
    />
  ) : (
    <Notice status="danger" title={failed}>
      {error instanceof OperationFailure
        ? refusalText(error, t)
        : failureText(error, t)}
    </Notice>
  );
}

function EndsIn({
  at,
  locale,
  t,
}: { at: string } & Pick<View, "locale" | "t">) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const clock = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(clock);
  }, []);
  const format = useMemo(
    () => new Intl.RelativeTimeFormat(locale, { numeric: "always" }),
    [locale],
  );
  const seconds = Math.ceil((Date.parse(at) - now) / 1000);
  if (seconds <= 0) return null;
  return (
    <time dateTime={at}>
      {t("ends", {
        time:
          seconds < 60
            ? format.format(seconds, "second")
            : format.format(Math.ceil(seconds / 60), "minute"),
      })}
    </time>
  );
}

function stateOf(session: Session | undefined, t: Translate) {
  if (!session) return t("state.inactive");
  if (session.approval) return t("state.approval");
  return session.state === "closed"
    ? t(`ended.${session.reason ?? "user"}`)
    : t(`state.${session.state}`);
}

function toneOf(session: Session | undefined, lost: boolean): Tone {
  if (lost || !session) return "default";
  if (session.state === "faulted") return "danger";
  return session.approval ? "warning" : "default";
}

/** Takes the focus along to the section when its action gives way to another. */
function Action({ children }: { children: ReactNode }) {
  return (
    <span ref={bequeathFocus} style={{ display: "contents" }}>
      {children}
    </span>
  );
}

/** Who can use which computer, for how long, and the one command to change that. */
export function ControlState({
  snapshot,
  lost,
  opening,
  closing,
  onOpen,
  onClose,
  children,
  view: { context, locale, t },
}: {
  snapshot: Snapshot;
  /** Whether the snapshot still holds is unknown for now. */
  lost: boolean;
  opening: Command;
  closing: Command;
  onOpen(leaseSeconds: number): void;
  onClose(session: Session): void;
  /** What the control waits for. */
  children?: ReactNode;
  view: View;
}) {
  const { host, configured, session } = snapshot;
  const [duration, setDuration] = useState<number>(LIMITS.defaultLeaseSeconds);
  const controlled = isControlled(session);
  // The next session needs the backend to have let go of this one.
  const stuck = session?.state === "faulted";
  const available = configured && !controlled && !stuck;
  return (
    <PanelSection aria-label={t("panel.title")} tabIndex={-1}>
      <RecordHeading
        icon={Monitor}
        title={host.hostname}
        description={
          <RecordMeta>
            <span role="status">
              <RecordMeta tone={toneOf(session, lost)}>
                {lost ? t("state.lost") : stateOf(session, t)}
              </RecordMeta>
            </span>
            {controlled && !lost && (
              <EndsIn at={session!.expiresAt} locale={locale} t={t} />
            )}
          </RecordMeta>
        }
        controls={
          controlled ? (
            <Action key="close">
              <Button
                variant="danger-soft"
                isPending={closing.running || session!.state === "stopping"}
                onClick={() => onClose(session!)}
              >
                {t("close.action")}
              </Button>
            </Action>
          ) : (
            available && (
              <Action key="open">
                <Select
                  aria-label={t("open.duration")}
                  disabled={opening.blocked}
                  value={duration}
                  onValueChange={setDuration}
                  options={DURATIONS.map((value) => ({
                    value,
                    label: formatMinutes(locale, value),
                  }))}
                />
                <Button
                  disabled={opening.blocked}
                  focusableWhenDisabled
                  isPending={opening.submitting}
                  onClick={() => onOpen(duration)}
                >
                  {t("open.action")}
                </Button>
              </Action>
            )
          )
        }
      />
      {children}
      {controlled ? (
        <CommandNotice command={closing} failed={t("close.failed")} t={t} />
      ) : (
        <CommandNotice command={opening} failed={t("open.failed")} t={t} />
      )}
      {stuck && (
        <Notice status="danger" action={settingsAction(context, "plugin", t)}>
          {t("stuck")}
        </Notice>
      )}
      {!configured && (
        <Notice action={settingsAction(context, "configuration", t)}>
          {t("setup")}
        </Notice>
      )}
      {available && <Metadata>{t("open.help")}</Metadata>}
    </PanelSection>
  );
}
