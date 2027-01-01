import { useRef } from "react";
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
  const saving = useRef<{ active: boolean; controller?: AbortController }>({
    active: false,
  });

  const save = async ({ asset, filename }: ReturnType<typeof preparedFile>) => {
    if (signal.aborted || saving.current.active) return;
    const controller = new AbortController();
    saving.current = { active: true, controller };
    const lifetime = AbortSignal.any([signal, controller.signal]);
    setTransfer({
      filename,
      received: 0,
      total: Number(asset.size),
    });
    const outcome = await downloadAsset(
      (input, owned) => operations.query(METHODS.download, input, owned),
      asset,
      lifetime,
      (received, total) => {
        if (!lifetime.aborted) setTransfer({ filename, received, total });
      },
    )
      .then((bytes) => {
        lifetime.throwIfAborted();
        saving.current.controller = undefined;
        return context.saveFile({ filename, mime: asset.mime, bytes });
      })
      .then(
        (result): Notice => ({ kind: "save", result, filename }),
        (error: unknown): Notice =>
          controller.signal.aborted
            ? { kind: "save", result: "canceled", filename }
            : { kind: "asset", asset, filename, error },
      );
    saving.current = { active: false };
    if (signal.aborted) return;
    tell(outcome);
    setTransfer(undefined);
  };

  return {
    save,
    transfer,
    cancelTransfer: () => saving.current.controller?.abort(),
  };
}
