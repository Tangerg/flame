import * as stylex from "@stylexjs/stylex";
import { flushSync } from "react-dom";
import { useEffect, useId, useRef, useState, type RefObject } from "react";
import { failureText, type Translate } from "@flame/component-sdk";
import { parseJSON } from "@frame/sdk/json";
import {
  Button,
  isImeKey,
  Callout,
  Disclosure,
  Facts,
  FormField,
  Metadata,
  PanelSection,
  RecordBody,
  RecordForm,
  RecordGroup,
  Select,
  TextArea,
  Toolbar,
  vocab,
  ListBox,
} from "@flame/ui";
import type { ExecuteInput, Surface } from "./types";
import { LIMITS } from "../contracts/limits";
import { Source } from "./result";
import { ENGINE_TOOLS } from "../contracts/tools";
import { type ComputerView } from "./controls";

// A reviewed call still targets the surface only while its session, worker and
// digest are unchanged.
function reviewTargetsSurface(
  review: ExecuteInput | undefined,
  surface: Surface | undefined,
): boolean {
  return (
    review !== undefined &&
    surface !== undefined &&
    review.sessionId === surface.sessionId &&
    review.workerId === surface.workerId &&
    review.surfaceDigest === surface.surfaceDigest
  );
}

function SurfaceContext({ surface, t }: { surface: Surface; t: Translate }) {
  return (
    <>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("context.instructions")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Source
              t={t}
              value={surface.instructions}
              label={t("context.instructions")}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("context.tools")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Source
              value={surface.toolsJSON}
              label={t("context.tools")}
              t={t}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("context.server")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Source
              value={surface.serverJSON}
              label={t("context.server")}
              t={t}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </>
  );
}

function ExecuteForm({
  surface,
  ready,
  pending,
  execute,
  editor,
  fallbackFocus,
  t,
}: {
  surface: Surface | undefined;
  ready: boolean;
  pending: boolean;
  execute(input: ExecuteInput): Promise<boolean>;
  editor: RefObject<HTMLTextAreaElement | null>;
  fallbackFocus: RefObject<HTMLElement | null>;
  t: Translate;
}) {
  const [tool, setTool] = useState<ExecuteInput["tool"]>("js");
  const [argumentsJSON, setArgumentsJSON] = useState("{}");
  const [review, setReview] = useState<ExecuteInput>();
  const [error, setError] = useState<string>();
  const errorId = useId();
  const cancel = useRef<HTMLButtonElement>(null);
  const reviewElement = useRef<HTMLElement>(null);
  useEffect(() => {
    if (review) cancel.current?.focus();
  }, [review]);
  const current = reviewTargetsSurface(review, surface);
  const editing = review === undefined && surface !== undefined;

  function closeReview() {
    const form = reviewElement.current;
    const ownedFocus = Boolean(
      form?.contains(form.ownerDocument.activeElement),
    );
    flushSync(() => setReview(undefined));
    if (ownedFocus)
      (surface ? editor.current : fallbackFocus.current)?.focus({
        preventScroll: true,
      });
  }

  function prepare() {
    if (!surface || !ready || pending) return;
    setError(undefined);
    try {
      const value = parseJSON(argumentsJSON);
      if (value === null || typeof value !== "object" || Array.isArray(value))
        throw new Error(t("execute.object"));
      setReview({
        sessionId: surface.sessionId,
        workerId: surface.workerId,
        surfaceDigest: surface.surfaceDigest,
        tool,
        argumentsJSON,
      });
    } catch (cause) {
      setError(failureText(cause));
      editor.current?.focus();
    }
  }

  return (
    <RecordGroup hidden={!surface && !review}>
      <Metadata>{t("execute.help")}</Metadata>
      {review && (
        <RecordForm
          ref={reviewElement}
          role="region"
          aria-label={t("execute.review")}
          onKeyDown={(event) => {
            if (
              event.key === "Escape" &&
              !event.defaultPrevented &&
              !pending &&
              !isImeKey(event.nativeEvent)
            ) {
              event.preventDefault();
              event.stopPropagation();
              closeReview();
            }
          }}
        >
          <Callout kind="warning">
            {t(
              review.tool === "js_reset"
                ? "execute.resetWarning"
                : "execute.warning",
            )}
          </Callout>
          <Facts
            values={[
              [t("session.id"), review.sessionId],
              [t("session.worker"), review.workerId],
              [t("execute.tool"), review.tool],
              [t("session.surface"), review.surfaceDigest],
            ]}
          />
          <Source
            value={review.argumentsJSON}
            label={t("execute.arguments")}
            t={t}
          />
          {surface && !current && (
            <Callout kind="warning">{t("execute.stale")}</Callout>
          )}
          <Toolbar label={t("execute.actions")}>
            <Button
              ref={cancel}
              disabled={pending}
              onClick={() => {
                closeReview();
              }}
              variant="ghost"
            >
              {t("execute.back")}
            </Button>
            <Button
              variant="primary"
              disabled={!ready || pending || !current}
              onClick={() => {
                const captured = review;
                closeReview();
                void execute(captured);
              }}
            >
              {t("execute.confirm")}
            </Button>
          </Toolbar>
        </RecordForm>
      )}
      <RecordGroup hidden={!editing}>
        <Select
          value={tool}
          disabled={!ready || pending}
          onValueChange={(value) => {
            setTool(value as ExecuteInput["tool"]);
            setArgumentsJSON("{}");
          }}
          items={ENGINE_TOOLS.map((value) => ({ value, label: value }))}
        >
          <Select.Trigger aria-label={t("execute.tool")}>
            <Select.Value />
            <Select.Indicator />
          </Select.Trigger>
          <Select.Popover>
            <ListBox>
              {(option) => (
                <ListBox.Item
                  id={option.value}
                  textValue={option.label}
                  disabled={option.disabled}
                >
                  {option.label}
                  <ListBox.ItemIndicator />
                </ListBox.Item>
              )}
            </ListBox>
          </Select.Popover>
        </Select>
        <FormField label={t("execute.arguments")}>
          <TextArea
            ref={editor}
            value={argumentsJSON}
            onChange={(event) => {
              setArgumentsJSON(event.target.value);
              setError(undefined);
            }}
            rows={8}
            maxLength={LIMITS.maxInputBytes}
            aria-describedby={error ? errorId : undefined}
            aria-invalid={error !== undefined || undefined}
            readOnly={!ready || pending}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            {...stylex.props(vocab.mono)}
          />
        </FormField>
        {error && (
          <div id={errorId} role="alert">
            <RecordBody>{error}</RecordBody>
          </div>
        )}
        <Button disabled={!ready || pending} onClick={prepare} variant="ghost">
          {t("execute.review")}
        </Button>
      </RecordGroup>
      {surface && <SurfaceContext surface={surface} t={t} />}
    </RecordGroup>
  );
}

export function ManualExecution({
  surface,
  ready,
  pending,
  execute,
  editor,
  fallbackFocus,
  t,
}: {
  surface: ComputerView["surface"];
  ready: boolean;
  pending: boolean;
  execute(input: ExecuteInput): Promise<boolean>;
  editor: RefObject<HTMLTextAreaElement | null>;
  fallbackFocus: RefObject<HTMLElement | null>;
  t: Translate;
}) {
  return (
    <PanelSection title={t("execute.title")}>
      {surface?.loading && <p role="status">{t("context.reading")}</p>}
      {surface?.error && (
        <div role="alert">
          <RecordBody>{surface.error}</RecordBody>
        </div>
      )}
      <ExecuteForm
        surface={surface?.value}
        ready={
          ready &&
          surface?.value !== undefined &&
          !surface.loading &&
          !surface.error
        }
        pending={pending}
        execute={execute}
        editor={editor}
        fallbackFocus={fallbackFocus}
        t={t}
      />
    </PanelSection>
  );
}
