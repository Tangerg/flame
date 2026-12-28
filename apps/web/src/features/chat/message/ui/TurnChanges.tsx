import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import {
  Button,
  DiffBody,
  DiffStat,
  Disclosure,
  handoffFocus,
  PageStepper,
  Tooltip,
  vocab,
} from "@flame/ui";
import { color, radius, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { changedLines, reviewFileName } from "@/features/agent/public/messagePresentation";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import { type TurnChange } from "@/features/chat/message/application/turnChanges";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { openWorkspaceFile, openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { AgentFileDisclosure, AgentFileRow } from "@/ui/agent/index";
import { useStepResize } from "@/ui/atoms/use-step-resize";
import { Icon, reveal, Surface, TextButton } from "@/ui/index";

const SHOWN = 4;

const styles = stylex.create({
  card: { display: "grid", gridTemplateColumns: "minmax(0, 1fr)", padding: space.s1_5 },
  head: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s2_5,
    paddingBlockEnd: space.s1,
  },
  title: { margin: 0, fontSize: "inherit", fontWeight: weight.medium, color: color.foreground },
  review: { marginInlineStart: "auto", marginInlineEnd: `calc(-1 * ${space.s1})` },
  pending: { visibility: "hidden" },
  files: { margin: 0, padding: 0, listStyle: "none" },
  detail: { minWidth: 0, marginBlockEnd: space.s1, borderRadius: radius.row, overflow: "clip" },
  steps: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s2_5,
    paddingBlock: space.s1_5,
  },
  more: { marginInlineStart: space.s2_5, marginBlock: space.s1 },
});

function FileSteps({ change: { patches, path } }: { change: TurnChange }) {
  const t = useT();
  const [selected, setSelected] = useState(1);
  const page = Math.min(selected, patches.length);
  const step = patches[page - 1]!;
  const body = useStepResize(String(page));
  return (
    <div {...stylex.props(styles.detail)}>
      {patches.length > 1 && (
        <div {...stylex.props(styles.steps, typeStep.uiSm, vocab.muted)}>
          <span aria-hidden="true">{t("turn.changes.edit")}</span>
          <PageStepper
            page={page}
            pages={patches.length}
            onPageChange={setSelected}
            labels={{
              page: t("turn.changes.edit"),
              previous: t("turn.changes.previous"),
              next: t("turn.changes.next"),
            }}
          />
          {step.revised && <span>{t("approval.settled.edited")}</span>}
        </div>
      )}
      <div ref={body} {...stylex.props(vocab.column, vocab.previewHeight, typeStep.code)}>
        <DiffBody
          key={page}
          label={path}
          patch={step.patch}
          layout="unified"
          excerpt={step.excerpt}
        />
      </div>
    </div>
  );
}

function RemainingFiles({ count, children }: { count: number; children: ReactNode }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const files = useRef<HTMLUListElement>(null);
  useLayoutEffect(() => {
    // New rows appear above the trigger. Tab from there would skip them all.
    if (open && trigger.current?.matches(":focus-visible"))
      handoffFocus(trigger.current, files.current?.querySelector("button"));
  }, [open]);
  return (
    <Disclosure open={open} onOpenChange={setOpen}>
      <Disclosure.Content>
        <ul ref={files} {...stylex.props(styles.files, typeStep.uiMd)}>
          {children}
        </ul>
      </Disclosure.Content>
      <Disclosure.Heading>
        <Disclosure.Trigger
          ref={trigger}
          render={
            <TextButton tone="muted" size="sm" className={stylex.props(styles.more).className}>
              {open ? t("workIndex.showLess") : t("turn.changes.more", { count })}
              <Disclosure.Indicator />
            </TextButton>
          }
        />
      </Disclosure.Heading>
    </Disclosure>
  );
}

/** The files a finished turn leaves changed. */
export function TurnChanges({
  changes,
  sessionId,
}: {
  changes: readonly TurnChange[];
  sessionId: string;
}) {
  const t = useT();
  const workspace = useWorkspace();
  const views = useWorkspaceViews();
  const canOpenFile = views.some(({ id }) => id === "file");
  const diffViews = views.filter(({ material }) => material === "diff");
  const canReview = useRuntimeCapability("git") && diffViews.length === 1;
  const { data: session, isPending: readingSession } = useAgentSessionSummary(sessionId);
  const workspaceId = session?.workspace.id;
  const checkout = useWorkspaceCheckout(canReview && workspaceId ? { workspaceId } : undefined);
  // Reserve the action while the checkout loads. A file opener here would
  // change its destination under the pointer as soon as Git answers.
  const pending = canReview && (readingSession || (!!workspaceId && checkout.isPending));
  const diffView = pending || checkout.data ? diffViews[0] : undefined;
  const more = changes.length > SHOWN + 1;
  const lines = changedLines(changes);

  function renderFile(change: TurnChange) {
    const { path, status, added, removed, patches } = change;
    const file = { ...reviewFileName(t, change), added, removed };
    if (change.revised && patches.length < 2)
      file.status = [file.status, t("approval.settled.edited")].filter(Boolean).join(" · ");
    const diff = diffView && !path.startsWith("/") ? diffView : undefined;
    const open = diff
      ? (origin: HTMLElement) => openWorkspaceViewAtPath(workspace, diff.id, path, origin)
      : canOpenFile && status !== "deleted"
        ? (origin: HTMLElement) => void openWorkspaceFile(workspace, path, undefined, origin)
        : undefined;
    return (
      <li key={path}>
        {patches.length ? (
          <AgentFileDisclosure
            file={file}
            defaultOpen={change.revised && changes.length === 1 && patches.length === 1}
            action={
              open && (
                <Tooltip.Button
                  aria-label={t(diff ? "turn.changes.review" : "tool.open.currentFile")}
                  aria-description={path}
                  variant="ghost"
                  size="sm"
                  isIconOnly
                  data-reveal="hover"
                  disabled={!!diff && pending}
                  className={
                    stylex.props(reveal.shown, !!diff && pending && styles.pending).className
                  }
                  onClick={({ currentTarget }) => open(currentTarget)}
                >
                  <Icon name="panel-r" size="sm" />
                </Tooltip.Button>
              )
            }
          >
            <FileSteps change={change} />
          </AgentFileDisclosure>
        ) : (
          <AgentFileRow file={file} onOpen={diff && pending ? undefined : open} />
        )}
      </li>
    );
  }

  return (
    <Surface inset="none" data-slot="turn-changes" className={stylex.props(styles.card).className}>
      {changes.length > 1 && (
        <div {...stylex.props(styles.head, typeStep.uiMd)}>
          <h3 {...stylex.props(styles.title)}>
            {t("turn.changes.title", { count: changes.length })}
          </h3>
          {lines && <DiffStat {...lines} styles={typeStep.uiSm} />}
          {diffView && (
            <Button
              variant="ghost"
              size="sm"
              disabled={pending}
              className={stylex.props(styles.review, pending && styles.pending).className}
              onClick={({ currentTarget }) =>
                openWorkspaceViewAtPath(workspace, diffView.id, "", currentTarget)
              }
            >
              {t("turn.changes.review")}
            </Button>
          )}
        </div>
      )}
      <ul {...stylex.props(styles.files, typeStep.uiMd)}>
        {(more ? changes.slice(0, SHOWN) : changes).map(renderFile)}
      </ul>
      {more && (
        <RemainingFiles count={changes.length - SHOWN}>
          {changes.slice(SHOWN).map(renderFile)}
        </RemainingFiles>
      )}
    </Surface>
  );
}
