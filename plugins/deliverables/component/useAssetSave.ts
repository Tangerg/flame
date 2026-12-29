import { useCallback, useMemo } from "react";
import { useContextState, type WorkbenchContext } from "@flame/component-sdk";
import { ASSET_MIME } from "../contracts/media";
import { METHODS } from "../contracts/methods";
import type { Asset, DocumentRead, Notice } from "./types";
import type { DeliverableOperations } from "./operations";
import { downloadAsset } from "./transfer";

export function preparedFile(asset: Asset, document?: DocumentRead) {
  const officePDF =
    asset.mime === ASSET_MIME.pdf &&
    document &&
    document.revision.format !== "pdf" &&
    document.assessments.some(
      (entry) =>
        entry.kind === "render" &&
        entry.assets.some((file) => file.id === asset.id),
    );
  const filename = officePDF
    ? document.revision.native.filename.replace(/\.(docx|pptx|xlsx)$/iu, "") +
      ".pdf"
    : asset.filename;
  return { asset, filename };
}

export function useAssetSave(
  context: WorkbenchContext,
  operations: DeliverableOperations,
  signal: AbortSignal,
  tell: (notice: Notice) => void,
) {
  const [transfer, setTransfer] = useContextState<{
    filename: string;
    received: number;
    total: number;
  }>(context);
  const saving = useMemo(
    () => ({
      active: false,
      controller: undefined as AbortController | undefined,
    }),
    [context],
  );

  const save = useCallback(
    async ({ asset, filename }: ReturnType<typeof preparedFile>) => {
      if (signal.aborted || saving.active) return;
      const controller = new AbortController();
      saving.controller = controller;
      saving.active = true;
      const lifetime = AbortSignal.any([signal, controller.signal]);
      setTransfer({
        filename,
        received: 0,
        total: Number(asset.size),
      });
      try {
        const bytes = await downloadAsset(
          (input, owned) => operations.query(METHODS.download, input, owned),
          asset,
          lifetime,
          (received, total) => {
            if (!lifetime.aborted) setTransfer({ filename, received, total });
          },
        );
        lifetime.throwIfAborted();
        saving.controller = undefined;
        const result = await context.saveFile({
          filename,
          mime: asset.mime,
          bytes,
        });
        if (!signal.aborted) tell({ kind: "save", result, filename });
      } catch (error) {
        if (!signal.aborted) {
          if (controller.signal.aborted) {
            tell({
              kind: "save",
              result: "canceled",
              filename,
            });
          } else {
            tell({ kind: "asset", asset, filename, error });
          }
        }
      } finally {
        saving.active = false;
        saving.controller = undefined;
        if (!signal.aborted) setTransfer(undefined);
      }
    },
    [context, operations, saving, setTransfer, signal, tell],
  );

  return {
    save,
    transfer,
    cancelTransfer: () => saving.controller?.abort(),
  };
}
