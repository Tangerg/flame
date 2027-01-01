import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { type ChangedFile, DiffBody, FileChanges, PageStepper, vocab } from "@flame/ui";
import { radius, space, type as typeStep } from "@flame/ui/tokens.stylex";
import { changedLines, reviewFileName } from "@/features/agent/public/messagePresentation";
import { useAgentSessionSummary } from "@/features/agent/public/session";
import type { TurnChange } from "@/features/chat/message/application/turnChanges";
import { useRuntimeCapability } from "@/features/connection/public/capabilities";
import { openWorkspaceFile, openWorkspaceViewAtPath } from "@/features/workspace/public/navigation";
import { useWorkspaceCheckout } from "@/features/workspace/public/queries";
import { useWorkspaceViews } from "@/features/workspace/public/views";
import { useWorkspace } from "@/features/workspace/public/workspace";
import { useT } from "@/lib/i18n/index";
import { useStepResize } from "@/ui/atoms/use-step-resize";

const styles = stylex.create({
  detail: { minWidth: 0, marginBlockEnd: space.s1, borderRadius: radius.row, overflow: "clip" },
  steps: {
    display: "flex",
    alignItems: "center",
    gap: space.s2,
    paddingInline: space.s2_5,
    paddingBlock: space.s1_5,
  },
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
      <div ref={body} {...stylex.props(vocab.column, vocab.sourceHeight, typeStep.code)}>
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

  function describe(change: TurnChange): ChangedFile {
    const { path, status, added, removed, patches } = change;
    const file = { ...reviewFileName(t, change), added, removed };
    if (change.revised && patches.length < 2) {
      file.status = [file.status, t("approval.settled.edited")].filter(Boolean).join(" · ");
    }
    const diff = diffView && !path.startsWith("/") ? diffView : undefined;
    const open = diff
      ? (origin: HTMLElement) => openWorkspaceViewAtPath(workspace, diff.id, path, origin)
      : canOpenFile && status !== "deleted"
        ? (origin: HTMLElement) => void openWorkspaceFile(workspace, path, undefined, origin)
        : undefined;
    if (!patches.length) return { ...file, onOpen: diff && pending ? undefined : open };
    return {
      ...file,
      preview: {
        defaultOpen: change.revised && changes.length === 1 && patches.length === 1,
        content: <FileSteps change={change} />,
        action: open && {
          label: t(diff ? "turn.changes.review" : "tool.open.currentFile"),
          pending: !!diff && pending,
          onOpen: open,
        },
      },
    };
  }

  return (
    <FileChanges
      title={t("turn.changes.title", { count: changes.length })}
      totals={changedLines(changes)}
      moreLabel={(count) => t("turn.changes.more", { count })}
      lessLabel={t("workIndex.showLess")}
      review={
        diffView && {
          label: t("turn.changes.review"),
          pending,
          onOpen: (origin) => openWorkspaceViewAtPath(workspace, diffView.id, "", origin),
        }
      }
      files={changes.map(describe)}
    />
  );
}
