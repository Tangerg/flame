import { useLayoutEffect, useMemo, useRef, useState } from "react";
import type { PrimitiveSchemaDefinition } from "@modelcontextprotocol/sdk/types.js";
import type { Translate } from "@flame/component-sdk";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import {
  bequeathFocus,
  Button,
  Checkbox,
  Dropdown,
  Facts,
  FormActions,
  FormField,
  FormGroup,
  Input,
  Link,
  RecordBody,
  RecordForm,
  RecordHeading,
  RecordMeta,
  Select,
  SplitButton,
  type Tone,
} from "@flame/ui";
import {
  fieldChoices,
  PermissionRequest,
  type NativePermission,
  type PermissionPersistence,
} from "../contracts/elicitation";
import { METHODS } from "../contracts/methods";
import { CommandNotice } from "./control";
import { externalURL, JSONSource, TechnicalDetails } from "./result";
import type { Approval, Snapshot } from "./types";
import type { View } from "./useComputer";
import { useCommand } from "./useCommand";

type DraftValue = string | boolean | string[];
type Draft = Readonly<Record<string, DraftValue>>;
type Field = PrimitiveSchemaDefinition;
type Answer = "accept" | PermissionPersistence | "decline";

const RISK_TONE: Record<string, Tone> = {
  medium: "warning",
  high: "danger",
  critical: "danger",
};

function riskOf({ riskLevel, subtitle }: NativePermission, t: Translate) {
  if (!riskLevel && !subtitle) return undefined;
  const level = riskLevel && t(`approval.risk.${riskLevel}`);
  return (
    <RecordMeta tone={RISK_TONE[riskLevel ?? "medium"]}>
      {[level?.startsWith("approval.") ? riskLevel : level, subtitle]
        .filter(Boolean)
        .join(" · ")}
    </RecordMeta>
  );
}

function initialDraft({ request }: PermissionRequest): Draft {
  if (request.mode === "url") return {};
  return Object.fromEntries(
    Object.entries(request.requestedSchema.properties).flatMap(
      ([name, { default: value }]) =>
        value === undefined
          ? []
          : [[name, typeof value === "number" ? String(value) : value]],
    ),
  );
}

const isNumber = ({ type }: Field) => type === "number" || type === "integer";

// A number travels as the JSON number that was typed. What is not one is left
// for the request's own check to refuse.
function numberOf(text: string): unknown {
  try {
    return parseJSON(text);
  } catch {
    return text;
  }
}

function contentOf(properties: Record<string, Field>, draft: Draft) {
  return Object.fromEntries(
    Object.entries(draft)
      .filter(([, value]) => value !== "")
      .map(([name, value]) => [
        name,
        isNumber(properties[name]!) ? numberOf(String(value)) : value,
      ]),
  );
}

// date-time stays a text field: the contract requires an offset that
// datetime-local cannot express.
const FORMAT_INPUT_TYPE = {
  email: "email",
  uri: "url",
  date: "date",
  "date-time": "text",
} as const;

function RequestedField({
  name,
  field,
  required,
  refused,
  value,
  onChange,
  disabled,
  t,
}: {
  name: string;
  field: Field;
  required: boolean;
  /** Why it cannot be sent as it is. */
  refused: string | undefined;
  value: DraftValue | undefined;
  onChange(value: DraftValue): void;
  disabled: boolean;
  t: Translate;
}) {
  const title = field.title ?? name;
  const messages = {
    label: required ? title : t("approval.optional", { label: title }),
    hint: field.description,
    error:
      refused &&
      (value === undefined || value === ""
        ? t("approval.missing")
        : t("approval.invalid", { reason: refused })),
  };
  const choices =
    field.type === "boolean"
      ? [
          { value: "true", label: t("approval.yes") },
          { value: "false", label: t("approval.no") },
        ]
      : fieldChoices(field);
  if (choices && field.type === "array") {
    const chosen = Array.isArray(value) ? value : [];
    return (
      <FormGroup {...messages}>
        {choices.map((choice) => (
          <Checkbox
            key={choice.value}
            disabled={disabled}
            checked={chosen.includes(choice.value)}
            onCheckedChange={(checked) =>
              onChange(
                checked
                  ? [...chosen, choice.value]
                  : chosen.filter((other) => other !== choice.value),
              )
            }
          >
            {choice.label}
          </Checkbox>
        ))}
      </FormGroup>
    );
  }
  if (choices) {
    return (
      <FormField {...messages}>
        <Select
          disabled={disabled}
          placeholder={t("approval.choose")}
          value={value === undefined || value === "" ? null : String(value)}
          onValueChange={(next) =>
            onChange(
              field.type === "boolean" && next !== "" ? next === "true" : next,
            )
          }
          options={[
            ...(required ? [] : [{ value: "", label: t("approval.leaveOut") }]),
            ...choices,
          ]}
        />
      </FormField>
    );
  }
  const format = "format" in field ? field.format : undefined;
  return (
    <FormField {...messages}>
      <Input
        type={format ? FORMAT_INPUT_TYPE[format] : "text"}
        inputMode={isNumber(field) ? "decimal" : undefined}
        value={typeof value === "string" ? value : ""}
        disabled={disabled}
        onChange={(event) => onChange(event.target.value)}
      />
    </FormField>
  );
}

/** What the engine asks for before it goes on, and the ways to answer it. */
export function PermissionCard({
  approval,
  control,
  view,
}: {
  approval: Approval;
  control: Snapshot;
  view: View;
}) {
  const { t } = view;
  const permission = useMemo(
    () => new PermissionRequest(approval.requestJSON),
    [approval.requestJSON],
  );
  const { request, native } = permission;
  const fields =
    request.mode === "url" ? {} : request.requestedSchema.properties;
  const required =
    request.mode === "url" ? [] : request.requestedSchema.required;
  const [draft, setDraft] = useState(() => initialDraft(permission));
  const [attempts, setAttempts] = useState(0);
  const [answer, setAnswer] = useState<Answer>();
  const reply = useCommand(view, METHODS.reply, control);
  const busy = reply.blocked || reply.output === true;
  const refused = permission.refusedFields(contentOf(fields, draft));
  const form = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (attempts) {
      form.current
        ?.querySelector<HTMLElement>('[aria-invalid="true"]')
        ?.focus();
    }
  }, [attempts]);

  function respond(next: Answer) {
    if (busy) return;
    const accepted = next !== "decline";
    if (accepted && refused.size) {
      setAttempts((count) => count + 1);
      return;
    }
    setAnswer(next);
    reply.send({
      sessionId: approval.sessionId,
      requestId: approval.id,
      responseJSON: stringifyJSON({
        action: accepted ? "accept" : "decline",
        ...(accepted &&
          request.mode !== "url" && { content: contentOf(fields, draft) }),
        ...(accepted && next !== "accept" && { _meta: { persist: next } }),
      }),
    });
  }

  const url = request.mode === "url" ? request.url : undefined;
  return (
    <RecordForm ref={bequeathFocus} aria-label={t("approval.title")}>
      <RecordHeading title={request.message} />
      {native && (
        <Facts
          layout="rows"
          values={[
            [t("approval.app"), native.app],
            [t("approval.risk"), riskOf(native, t)],
          ]}
        />
      )}
      {url !== undefined && (
        <RecordBody>
          <Link
            href={externalURL(url)}
            target="_blank"
            rel="noopener noreferrer"
          >
            {url}
            <Link.Icon />
          </Link>
        </RecordBody>
      )}
      {Object.keys(fields).length > 0 && (
        <div ref={form} style={{ display: "contents" }}>
          {Object.entries(fields).map(([name, field]) => (
            <RequestedField
              key={name}
              name={name}
              field={field}
              required={required?.includes(name) ?? false}
              refused={attempts ? refused.get(name) : undefined}
              value={draft[name]}
              onChange={(value) =>
                setDraft((current) => ({ ...current, [name]: value }))
              }
              disabled={busy}
              t={t}
            />
          ))}
        </div>
      )}
      <CommandNotice command={reply} failed={t("approval.failed")} t={t} />
      <FormActions label={t("approval.title")}>
        <Button
          variant="tertiary"
          disabled={busy}
          focusableWhenDisabled
          isPending={reply.submitting && answer === "decline"}
          onClick={() => respond("decline")}
        >
          {t("approval.decline")}
        </Button>
        <SplitButton
          disabled={busy}
          focusableWhenDisabled
          isPending={reply.submitting && answer !== "decline"}
          onClick={() => respond("accept")}
          menuLabel={t("approval.more")}
          menu={native?.persist.map((scope) => (
            <Dropdown.Item key={scope} onClick={() => respond(scope)}>
              {t(`approval.${scope}`)}
            </Dropdown.Item>
          ))}
        >
          {t(
            native
              ? "approval.once"
              : url
                ? "approval.done"
                : "approval.submit",
          )}
        </SplitButton>
      </FormActions>
      <TechnicalDetails t={t}>
        <Facts
          layout="rows"
          values={[
            [t("tech.request"), approval.id],
            [t("tech.operation"), approval.operationId],
          ]}
        />
        <JSONSource
          value={approval.requestJSON}
          label={t("tech.requestData")}
          t={t}
        />
      </TechnicalDetails>
    </RecordForm>
  );
}
