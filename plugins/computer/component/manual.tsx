import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { SnapshotStatus, useRuntimeSnapshot } from "@flame/component-sdk";
import { stringifyJSON } from "@frame/sdk/json";
import {
  Button,
  ConfirmDialog,
  DialogPresence,
  Disclosure,
  FormActions,
  FormField,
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
    worker,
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
  const [tool, setTool] = useState<EngineTool>("js");
  const [resetting, setResetting] = useState(false);
  const run = useCommand(view, METHODS.execute, control);
  const ready = session.state === "ready" && !run.running;
  const runnable = ready && code.trim() !== "";

  function start(next: EngineTool) {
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
    <Disclosure>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {t("action.execute")}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>
          <FormField label={t("code")} hint={t("manual.hint")}>
            <TextArea
              {...stylex.props(vocab.mono)}
              rows={6}
              value={code}
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="none"
              onChange={(event) => onCodeChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key !== "Enter" || !(event.metaKey || event.ctrlKey))
                  return;
                event.preventDefault();
                if (runnable) start("js");
              }}
            />
          </FormField>
          <FormActions label={t("action.execute")}>
            <Button
              variant="ghost"
              disabled={!ready}
              focusableWhenDisabled
              isPending={run.running && tool === "js_reset"}
              onClick={() => setResetting(true)}
            >
              {t("action.reset")}
            </Button>
            <Button
              variant="tertiary"
              disabled={!runnable}
              focusableWhenDisabled
              isPending={run.running && tool === "js"}
              onClick={() => start("js")}
            >
              {t("manual.run")}
            </Button>
          </FormActions>
          <CommandNotice command={run} failed={t("manual.failed")} t={t} />
          {run.output && (
            <OperationDetails
              id={run.output.commandId}
              settled
              withoutCode
              view={view}
            />
          )}
          <Disclosure>
            <Disclosure.Heading>
              <Disclosure.Trigger>
                {t("guide.title")}
                <Disclosure.Indicator />
              </Disclosure.Trigger>
            </Disclosure.Heading>
            <Disclosure.Content>
              <Disclosure.Body>
                <EngineGuide worker={session.workerId} view={view} />
              </Disclosure.Body>
            </Disclosure.Content>
          </Disclosure>
        </Disclosure.Body>
      </Disclosure.Content>
      <DialogPresence>
        {resetting && (
          <ConfirmDialog
            open
            destructive
            title={t("reset.title")}
            description={t("reset.text")}
            confirmLabel={t("action.reset")}
            cancelLabel={t("common.cancel")}
            onCancel={() => setResetting(false)}
            onConfirm={() => {
              setResetting(false);
              start("js_reset");
            }}
          />
        )}
      </DialogPresence>
    </Disclosure>
  );
}
