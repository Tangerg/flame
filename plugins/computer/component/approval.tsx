import { useEffect, useId, useMemo, useRef, useState } from "react";
import type { PrimitiveSchemaDefinition } from "@modelcontextprotocol/sdk/types.js";
import { failureText, type Translate } from "@flame/component-sdk";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import {
  Button,
  Callout,
  Checkbox,
  Disclosure,
  Facts,
  FormField,
  FormSection,
  Metadata,
  RecordBody,
  RecordForm,
  RecordGroup,
  Select,
  Toolbar,
  Input,
  ListBox,
  Label,
} from "@flame/ui";
import {
  fieldChoices,
  PermissionRequest,
  type FieldChoice,
  type PermissionPersistence,
} from "../contracts/elicitation";
import type { Approval, ReplyInput } from "./types";
import { externalURL, Source } from "./result";

type DraftValue = string | boolean | string[];
type Field = PrimitiveSchemaDefinition;

function initialValues(request: PermissionRequest): Record<string, DraftValue> {
  if (request.request.mode === "url") return {};
  return Object.fromEntries(
    Object.entries(request.request.requestedSchema.properties)
      .filter(([, field]) => field.default !== undefined)
      .map(([key, field]) => [
        key,
        typeof field.default === "number"
          ? String(field.default)
          : field.default!,
      ]),
  );
}

const PERSISTENCE_LABEL: Record<PermissionPersistence, string> = {
  session: "approval.session",
  always: "approval.always",
};

// date-time stays a text field: the contract requires an offset that
// datetime-local cannot express.
const FORMAT_INPUT_TYPE = {
  email: "email",
  uri: "url",
  date: "date",
  "date-time": "text",
} as const;

interface ControlProps<Value extends DraftValue> {
  title: string;
  value: DraftValue | undefined;
  update(value: Value | undefined): void;
  disabled: boolean;
}

function ChoiceSet({
  title,
  options,
  value,
  update,
  disabled,
}: ControlProps<string[]> & { options: FieldChoice[] }) {
  const selected = Array.isArray(value) ? value : [];
  return (
    <FormSection title={title}>
      {options.map((option) => (
        <Checkbox
          key={option.value}
          checked={selected.includes(option.value)}
          disabled={disabled}
          onCheckedChange={(checked) =>
            update(
              checked
                ? [...selected, option.value]
                : selected.filter((item) => item !== option.value),
            )
          }
        >
          <Checkbox.Content>
            <Checkbox.Control>
              <Checkbox.Indicator />
            </Checkbox.Control>
            <Label>{option.label}</Label>
          </Checkbox.Content>
        </Checkbox>
      ))}
    </FormSection>
  );
}

function BooleanSelect({
  title,
  value,
  update,
  disabled,
  t,
}: ControlProps<boolean> & { t: Translate }) {
  return (
    <Select
      value={value === undefined ? "unset" : value ? "true" : "false"}
      disabled={disabled}
      onValueChange={(selected) =>
        update(selected === "unset" ? undefined : selected === "true")
      }
      items={[
        { value: "unset", label: t("approval.choose") },
        { value: "true", label: t("approval.true") },
        { value: "false", label: t("approval.false") },
      ]}
    >
      <Select.Trigger aria-label={title}>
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
  );
}

function ChoiceSelect({
  title,
  options,
  value,
  update,
  disabled,
  t,
}: ControlProps<string> & { options: FieldChoice[]; t: Translate }) {
  const selected = options.findIndex((option) => option.value === value);
  return (
    <Select
      value={selected < 0 ? "" : String(selected)}
      disabled={disabled}
      onValueChange={(selected) =>
        update(selected === "" ? undefined : options[Number(selected)]!.value)
      }
      items={[
        { value: "", label: t("approval.choose") },
        ...options.map((option, index) => ({
          value: String(index),
          label: option.label,
        })),
      ]}
    >
      <Select.Trigger aria-label={title}>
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
  );
}

function TextControl({
  id,
  field,
  title,
  value,
  update,
  disabled,
  required,
  described,
}: ControlProps<string> & {
  id: string;
  field: Field;
  required: boolean;
  described: boolean;
}) {
  const format = "format" in field ? field.format : undefined;
  return (
    <FormField label={title}>
      <Input
        id={id}
        type={format ? FORMAT_INPUT_TYPE[format] : "text"}
        inputMode={
          field.type === "number" || field.type === "integer"
            ? "decimal"
            : undefined
        }
        value={typeof value === "string" ? value : ""}
        disabled={disabled}
        required={required}
        aria-describedby={described ? `${id}-description` : undefined}
        onChange={(event) => update(event.target.value)}
      />
    </FormField>
  );
}

function PermissionField({
  name,
  field,
  required,
  value,
  update,
  disabled,
  t,
}: {
  name: string;
  field: Field;
  required: boolean;
  value: DraftValue | undefined;
  update(value: DraftValue | undefined): void;
  disabled: boolean;
  t: Translate;
}) {
  const id = useId();
  const title =
    (field.title ?? name) + (required ? t("approval.required") : "");
  const options = fieldChoices(field);
  const description = field.description;
  const control = { title, value, update, disabled };
  return (
    <RecordGroup>
      {field.type === "array" && options ? (
        <ChoiceSet {...control} options={options} />
      ) : field.type === "boolean" ? (
        <BooleanSelect {...control} t={t} />
      ) : options ? (
        <ChoiceSelect {...control} options={options} t={t} />
      ) : (
        <TextControl
          {...control}
          id={id}
          field={field}
          required={required}
          described={description !== undefined}
        />
      )}
      {description && (
        <Metadata id={`${id}-description`}>{description}</Metadata>
      )}
    </RecordGroup>
  );
}

// Number fields travel as JSON numbers; an empty number field is omitted.
function submittedContent(
  properties: Record<string, { type: string }>,
  draft: Record<string, DraftValue>,
): Record<string, unknown> {
  const content: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(draft)) {
    const numeric =
      properties[key]!.type === "number" || properties[key]!.type === "integer";
    if (!numeric) content[key] = value;
    else if (value !== "") content[key] = parseJSON(String(value));
  }
  return content;
}

// Only an accepted form answer carries content; a URL request never does.
function permissionResponse(
  action: "accept" | "decline" | "cancel",
  request: PermissionRequest["request"],
  draft: Record<string, DraftValue>,
  persist: PermissionPersistence | undefined,
): string {
  const content =
    action === "accept" && request.mode !== "url"
      ? submittedContent(request.requestedSchema.properties, draft)
      : undefined;
  return stringifyJSON({
    action,
    ...(content ? { content } : {}),
    ...(persist ? { _meta: { persist } } : {}),
  });
}

export function ApprovalForm({
  approval,
  pending,
  respond,
  beforeRespond,
  t,
}: {
  approval: Approval;
  pending: boolean;
  respond(input: ReplyInput): Promise<boolean>;
  beforeRespond(source: HTMLElement): void;
  t: Translate;
}) {
  const permission = useMemo(
    () => new PermissionRequest(approval.requestJSON),
    [approval.requestJSON],
  );
  const [draft, setDraft] = useState(() => initialValues(permission));
  const [error, setError] = useState<string>();
  const [submitted, setSubmitted] = useState(false);
  const lifetime = useMemo(() => new AbortController(), []);
  useEffect(() => () => lifetime.abort(), [lifetime]);
  const request = permission.request;
  const native = permission.native;
  const disabled = pending || submitted;
  const form = useRef<HTMLElement>(null);

  async function answer(
    action: "accept" | "decline" | "cancel",
    persist?: PermissionPersistence,
  ) {
    if (disabled) return;
    setError(undefined);
    try {
      const responseJSON = permissionResponse(action, request, draft, persist);
      permission.reply(responseJSON);
      if (form.current) beforeRespond(form.current);
      if (
        (await respond({
          sessionId: approval.sessionId,
          requestId: approval.id,
          responseJSON,
        })) &&
        !lifetime.signal.aborted
      )
        setSubmitted(true);
    } catch (cause) {
      if (!lifetime.signal.aborted) setError(failureText(cause));
    }
  }

  return (
    <RecordForm ref={form} aria-label={t("approval.title")}>
      <Callout kind="important">
        <RecordBody>{request.message}</RecordBody>
      </Callout>
      {native && (
        <Facts
          values={[
            [t("approval.app"), native.app],
            [t("approval.risk"), native.riskLevel],
          ]}
        />
      )}
      {native?.subtitle && <Callout kind="warning">{native.subtitle}</Callout>}
      {error && (
        <div role="alert">
          <RecordBody>{error}</RecordBody>
        </div>
      )}
      {submitted && <p role="status">{t("approval.sent")}</p>}
      {request.mode === "url" ? (
        <RecordGroup>
          <Metadata>{t("approval.urlHelp")}</Metadata>
          {externalURL(request.url) ? (
            <a
              href={externalURL(request.url)}
              target="_blank"
              rel="noopener noreferrer"
            >
              {request.url}
            </a>
          ) : (
            <RecordBody>{request.url}</RecordBody>
          )}
        </RecordGroup>
      ) : (
        !native && (
          <FormSection title={t("approval.fields")}>
            {Object.entries(request.requestedSchema.properties).map(
              ([name, field]) => (
                <PermissionField
                  key={name}
                  name={name}
                  field={field}
                  value={draft[name]}
                  required={
                    request.requestedSchema.required?.includes(name) ?? false
                  }
                  disabled={disabled}
                  update={(value) =>
                    setDraft((previous) => {
                      const next = { ...previous };
                      if (value === undefined) delete next[name];
                      else next[name] = value;
                      return next;
                    })
                  }
                  t={t}
                />
              ),
            )}
          </FormSection>
        )
      )}
      <Toolbar label={t("approval.actions")}>
        <Button
          variant="primary"
          disabled={disabled}
          focusableWhenDisabled
          onClick={() => void answer("accept")}
        >
          {t(native ? "approval.once" : "approval.accept")}
        </Button>
        {native?.persist.map((scope) => (
          <Button
            key={scope}
            disabled={disabled}
            focusableWhenDisabled
            onClick={() => void answer("accept", scope)}
            variant="ghost"
          >
            {t(PERSISTENCE_LABEL[scope])}
          </Button>
        ))}
        <Button
          disabled={disabled}
          focusableWhenDisabled
          onClick={() => void answer("decline")}
          variant="ghost"
        >
          {t("approval.decline")}
        </Button>
        <Button
          disabled={disabled}
          focusableWhenDisabled
          onClick={() => void answer("cancel")}
          variant="ghost"
        >
          {t("approval.cancel")}
        </Button>
      </Toolbar>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("approval.original")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <RecordGroup>
              <Facts
                values={[
                  [t("approval.request"), approval.id],
                  [t("approval.operation"), approval.operationId],
                ]}
              />
              <Source
                value={approval.requestJSON}
                label={t("approval.original")}
                t={t}
              />
            </RecordGroup>
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </RecordForm>
  );
}
