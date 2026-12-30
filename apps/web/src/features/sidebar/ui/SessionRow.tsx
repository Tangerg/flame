import { Briefcase, Folder } from "@flame/icons/react";
import { useRef } from "react";
import { NavRow, type NavRowProps } from "@flame/ui";
import { useLocale, useT } from "@/lib/i18n/index";
import { sessionSignal, type WorkSession } from "@/features/navigation/public/workIndex";
import { sessionDisplayTitle } from "@/features/agent/public/session";
import { SessionActionsMenu } from "@/features/navigation/public/SessionActionsMenu";
import { SIGNAL_LABEL, WorkMark } from "./WorkMark";

interface Props {
  session: WorkSession;
  detail?: string;
  note?: string;
  active: NavRowProps["active"];
  indented?: boolean;
  onSelect: (id: string) => void;
}

export function SessionRow({ session, detail, note, active, indented = false, onSelect }: Props) {
  const rowRef = useRef<HTMLButtonElement>(null);
  const t = useT();
  const locale = useLocale();
  const signal = sessionSignal(session);
  const status = signal && t(SIGNAL_LABEL[signal]);
  const title = sessionDisplayTitle(t, session.title);
  const name = [title, detail ?? note].filter(Boolean).join(" — ");
  const project = session.projectName ?? (session.projectId ? t("projects.unknown") : undefined);

  return (
    <SessionActionsMenu
      session={session}
      displayName={name}
      finalFocus={rowRef}
      renderTarget={(more) => (
        <div>
          <NavRow
            ref={rowRef}
            data-work-session={indented ? undefined : session.id}
            data-group-session={indented ? session.id : undefined}
            onClick={() => onSelect(session.id)}
            aria-current={active ? "page" : undefined}
            aria-label={[
              name,
              session.preferences.favorite ? t("session.status.pinned") : undefined,
              status,
            ]
              .filter((part) => part !== undefined)
              .join(" — ")}
            active={active}
            indent={indented ? "nested" : "none"}
            preview={{
              time: { locale, value: session.time },
              facts: [
                { icon: Briefcase, value: project },
                { icon: Folder, value: session.workspace.path, dir: "ltr" },
              ],
            }}
            detail={detail && <bdi>{detail}</bdi>}
            note={signal ? undefined : note}
            action={more}
            trailing={signal && <WorkMark signal={signal} />}
          >
            {title}
          </NavRow>
        </div>
      )}
    />
  );
}
