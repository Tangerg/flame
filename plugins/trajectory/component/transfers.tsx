import { useEffect, useState, useRef } from "react";
import {
  type WorkbenchContext,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import {
  asSessionId,
  type ExportFormat,
  type RestorePreview,
} from "@flame/runtime-client";
import { AlertDialog, Button } from "@flame/ui";
import { catalogs } from "./catalogs";
import {
  createSessionImport,
  type ImportChoice,
  type OriginalImport,
} from "./importSession";

type Review = {
  review: RestorePreview;
  workspace: string;
  originals: readonly OriginalImport[];
  decide: (choice: ImportChoice) => void;
};

async function saveSessionExport(
  context: WorkbenchContext,
  sessionId: string,
  format: ExportFormat,
  signal: AbortSignal,
): Promise<void> {
  signal.throwIfAborted();
  const { file, createdAt } = await context.track(async () => {
    const { card } = await context.runtime.sessions.get(
      asSessionId(sessionId),
      signal,
    );
    return context.runtime.history.export(
      {
        sessionId,
        historyId: card.session.historyId,
        format,
        ...(format === "trajectory" ? { includeChildren: true } : {}),
      },
      signal,
    );
  });
  const bytes = await context.track(() =>
    context.runtime.content.read(file, signal),
  );
  signal.throwIfAborted();
  const stamp = new Date(createdAt)
    .toISOString()
    .replace(/[:.]/g, "-")
    .slice(0, 19);
  await context.saveFile({
    filename: `flame-${sessionId}-${format}-${stamp}.${format === "markdown" ? "md" : "json"}`,
    mime: file.mediaType,
    bytes,
  });
}

export function SessionTransfers({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const [pending, setPending] = useState<Review>();
  const cancel = useRef<HTMLButtonElement>(null);
  const [importSession] = useState(() =>
    createSessionImport(
      (review, workspace, signal, originals) =>
        new Promise((resolve) => {
          signal.throwIfAborted();
          const stop = () => decide("cancel");
          const decide = (accepted: ImportChoice) => {
            signal.removeEventListener("abort", stop);
            setPending(undefined);
            resolve(accepted);
          };
          signal.addEventListener("abort", stop, { once: true });
          setPending({ review, workspace, decide, originals });
        }),
    ),
  );
  useEffect(() => {
    const stopImport = context.registerCommand({
      id: "import-json",
      label: t("import.json"),
      run: (invocation) => importSession(context, invocation, t),
    });
    const commands = [
      { id: "markdown", label: t("export.markdown"), format: "markdown" },
      { id: "json", label: t("export.json"), format: "archive" },
      { id: "trajectory", label: t("export.trajectory"), format: "trajectory" },
    ] as const;
    const stops = commands.map(({ id, label, format }) =>
      context.registerCommand({
        id,
        label,
        run: ({ sessionId, signal }) =>
          sessionId
            ? saveSessionExport(context, sessionId, format, signal)
            : undefined,
      }),
    );
    return () => {
      stopImport();
      for (const stop of stops) stop();
    };
  }, [context, importSession, t]);
  if (!pending) return null;
  const { review, workspace, decide } = pending;
  const replacing = review.existing !== undefined;
  return (
    <AlertDialog
      open
      onOpenChange={(open) => {
        if (!open) decide("cancel");
      }}
    >
      <AlertDialog.Backdrop>
        <AlertDialog.Container size="sm" initialFocus={cancel}>
          <AlertDialog.Dialog>
            <AlertDialog.Header>
              {replacing && <AlertDialog.Icon status="danger" />}
              <AlertDialog.Heading>
                {t(replacing ? "import.replace" : "import.create")}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              <AlertDialog.Description>
                {t("import.review", {
                  id: review.sessionId,
                  workspace,
                  roots: String(review.roots),
                  items: String(review.items),
                  effects: String(review.unresolved.length),
                })}
                {review.existing &&
                  " " +
                    t("import.overwrite", {
                      history: review.existing.historyId,
                    })}
              </AlertDialog.Description>
            </AlertDialog.Body>
            {pending.originals.map((original) => (
              <Button
                variant="secondary"
                key={original.id}
                onClick={() => decide({ original: original.id })}
              >
                {t("import.resume")} ·{" "}
                {original.mode === "replace"
                  ? t("import.replace")
                  : t("import.create")}{" "}
                · {original.historyId ?? original.id}
              </Button>
            ))}
            <AlertDialog.Footer>
              <Button
                ref={cancel}
                variant="tertiary"
                onClick={() => decide("cancel")}
              >
                {t("import.cancel")}
              </Button>
              <Button
                variant={replacing ? "danger" : "primary"}
                disabled={review.blockedBy.length > 0}
                onClick={() => decide("new")}
              >
                {t(replacing ? "import.replace" : "import.create")}
              </Button>
            </AlertDialog.Footer>
          </AlertDialog.Dialog>
        </AlertDialog.Container>
      </AlertDialog.Backdrop>
    </AlertDialog>
  );
}
