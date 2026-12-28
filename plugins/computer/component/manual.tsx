import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { SnapshotStatus, useRuntimeSnapshot } from "@flame/component-sdk";
import { stringifyJSON } from "@frame/sdk/json";
import {
  Button,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  FormActions,
  FormField,
  isImeKey,
  TextArea,
  vocab,
} from "@flame/ui";
import { METHODS } from "../contracts/methods";
import type { EngineTool } from "../contracts/tools";
import { CommandNotice } from "./control";
import { JSONSource, OperationDetails, Source } from "./result";
import type { Session, Snapshot, Surface } from "./types";
import type { View } from "./useComputer";
import { useCommand } from "./useCommand";

function EngineGuide({ worker, view }: { worker: string; view: View }) {
  const { context, operations, t } = view;
  const guide = useRuntimeSnapshot<Surface>(
    context,
    [],
    (signal) => operations.query(METHODS.context, {}, signal),
    { subject: worker },
  );
  return (
    <>
      <SnapshotStatus snapshot={guide} failed={t("guide.unread")} t={t} />
      {guide.value && (
        <>
          <Source
            value={guide.value.instructions}
            label={t("guide.instructions")}
            t={t}
          />
          <JSONSource
            value={guide.value.toolsJSON}
            label={t("guide.tools")}
            t={t}
          />
          <JSONSource
            value={guide.value.serverJSON}
            label={t("guide.engine")}
            t={t}
          />
        </>
      )}
    </>
  );
}

/** Runs code on the computer as the agent does. */
export function ManualRun({
  session,
  control,
  code,
  onCodeChange,
  view,
}: {
  session: Session;
  control: Snapshot;
  /** Kept by the view, so that it survives the control it was written under. */
  code: string;
  onCodeChange(code: string): void;
  view: View;
}) {
  const { t } = view;
  const editor = useRef<HTMLTextAreaElement>(null);
  const [tool, setTool] = useState<EngineTool>("js");
  const [resetting, setResetting] = useState<string>();
  const run = useCommand(view, METHODS.execute, control);
  const ready = session.state === "ready" && !run.blocked;
  const runnable = ready && code.trim() !== "";
  const canReset = ready && session.workerId === resetting;

  function start(next: EngineTool) {
    if (next === "js" ? !runnable : !canReset) return;
    setTool(next);
    run.send({
      sessionId: session.id,
      workerId: session.workerId,
      surfaceDigest: session.surfaceDigest!,
      tool: next,
      argumentsJSON: stringifyJSON(next === "js" ? { code } : {}),
    });
  }

  return (
    <>
      <Disclosure summary={t("action.execute")}>
        <FormField label={t("code")} hint={t("manual.hint")}>
          <TextArea
            ref={editor}
            {...stylex.props(vocab.mono)}
            rows={6}
            value={code}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            onChange={(event) => onCodeChange(event.target.value)}
            onKeyDown={(event) => {
              if (
                event.key !== "Enter" ||
                !(event.metaKey || event.ctrlKey) ||
                isImeKey(event.nativeEvent)
              )
                return;
              event.preventDefault();
              if (!event.repeat) start("js");
            }}
          />
        </FormField>
        <FormActions label={t("action.execute")}>
          <Button
            variant="ghost"
            disabled={!ready}
            focusableWhenDisabled
            isPending={run.submitting && tool === "js_reset"}
            onClick={() => setResetting(session.workerId)}
          >
            {t("action.reset")}
          </Button>
          <Button
            variant="tertiary"
            disabled={!runnable}
            focusableWhenDisabled
            isPending={run.submitting && tool === "js"}
            onClick={() => start("js")}
          >
            {t("manual.run")}
          </Button>
        </FormActions>
        <CommandNotice
          command={run}
          failed={t("manual.failed")}
          finalFocus={editor}
          t={t}
        />
        {run.output && (
          <OperationDetails
            id={run.output.commandId}
            settled
            editorCode={code}
            view={view}
          />
        )}
        <Disclosure summary={t("guide.title")}>
          <EngineGuide worker={session.workerId} view={view} />
        </Disclosure>
      </Disclosure>
      <DialogPresence>
        {resetting && (
          <ConfirmDialog
            open
            destructive
            title={t("reset.title")}
            description={t("reset.text")}
            invalidated={!canReset && t("refused.overtaken")}
            confirmLabel={t("action.reset")}
            cancelLabel={t("common.cancel")}
            onCancel={() => setResetting(undefined)}
            onConfirm={() => {
              setResetting(undefined);
              start("js_reset");
            }}
          />
        )}
      </DialogPresence>
    </>
  );
}
