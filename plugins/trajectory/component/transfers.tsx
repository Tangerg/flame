import { useEffect, useState, useRef } from "react";
import {
  type WorkbenchContext,
  type PluginComponentProps,
  useTranslator,
} from "@flame/component-sdk";
import { asSessionId, type ExportFormat } from "@flame/runtime-client";
import { AlertDialog, Button, Facts, Notice } from "@flame/ui";
import { catalogs } from "./catalogs";
import {
  createSessionImport,
  type ImportChoice,
  type ImportProposal,
} from "./importSession";

type Review = ImportProposal & { decide: (choice: ImportChoice) => void };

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
      (proposal, signal) =>
        new Promise((resolve) => {
          signal.throwIfAborted();
          const stop = () => decide("cancel");
          const decide = (accepted: ImportChoice) => {
            signal.removeEventListener("abort", stop);
            setPending(undefined);
            resolve(accepted);
          };
          signal.addEventListener("abort", stop, { once: true });
          setPending({ ...proposal, decide });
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
  const { title, folder, review, originals, decide } = pending;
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
                {t(replacing ? "import.replaceTitle" : "import.createTitle", {
                  title,
                })}
              </AlertDialog.Heading>
            </AlertDialog.Header>
            <AlertDialog.Body>
              {replacing && (
                <AlertDialog.Description>
                  {t("import.overwrite")}
                </AlertDialog.Description>
              )}
              <Facts
                layout="rows"
                values={[
                  [t("import.folder"), folder],
                  [t("kind.run"), review.roots],
                  [t("import.items"), review.items],
                  [t("import.unresolved"), review.unresolved.length || null],
                ]}
              />
              {originals.map((original) => (
                <Notice
                  key={original.id}
                  status="warning"
                  title={t(`import.unsettled.${original.mode}`)}
                  action={{
                    label: t("common.checkResult"),
                    onClick: () => decide({ original: original.id }),
                  }}
                />
              ))}
              {review.blockedBy.map((reason) => (
                <Notice key={reason} status="warning">
                  {t(`import.blocked.${reason}`)}
                </Notice>
              ))}
            </AlertDialog.Body>
            <AlertDialog.Footer>
              <Button
                ref={cancel}
                variant="tertiary"
                onClick={() => decide("cancel")}
              >
                {t("common.cancel")}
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
