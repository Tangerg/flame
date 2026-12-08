import * as stylex from "@stylexjs/stylex";
import {
  type ReactNode,
  type RefObject,
  useId,
  useLayoutEffect,
  useRef,
} from "react";
import { Plus, X } from "@flame/icons/react";
import * as token from "@flame/ui/tokens.stylex";
import type { Translate } from "@flame/component-sdk";
import {
  Button,
  FormField,
  FormGroup,
  FormRow,
  Icon,
  Switch,
  TextArea,
  Input,
  vocab,
  Tooltip,
} from "@flame/ui";
import {
  CLEAR,
  MCPServerEdit,
  PRESERVE,
  type ArgumentRow,
  type MCPServerFields,
  type PairRow,
  type SecretEdit,
} from "./draft";

const split = {
  display: "flex",
  justifyContent: "space-between",
  alignItems: "center",
  gap: token.layout.contentGap,
} as const;

const entry = {
  display: "grid",
  gridTemplateColumns: "minmax(0, 1fr) auto",
  gap: token.space.s2,
  alignItems: "start",
} as const;

const pair = {
  ...entry,
  gridTemplateColumns: "minmax(0, 2fr) minmax(0, 3fr)",
};

const entryHeight = "max(var(--control-height-sm), var(--control-target-min))";

const entryArea = {
  minHeight: entryHeight,
  lineHeight: token.leading.tight,
  paddingBlock: `max(0px, calc((${entryHeight} - 1lh) / 2 - ${token.edge.control}))`,
  resize: "none",
} as const;

export const LITERAL_INPUT = {
  autoCapitalize: "none",
  autoCorrect: "off",
  spellCheck: false,
} as const;

export function FieldIssue({
  id,
  shown,
  message,
}: {
  id: string;
  shown: boolean;
  message: string;
}) {
  if (!shown) return null;
  return (
    <span
      id={id}
      role="alert"
      style={{ color: token.color.dangerSoftForeground }}
    >
      {message}
    </span>
  );
}

function FieldWarning({ message }: { message: string }) {
  return (
    <span style={{ color: token.color.warningSoftForeground }}>{message}</span>
  );
}

function ClearStoredSecret({
  label,
  clear,
  disabled,
  onChange,
}: {
  label: string;
  clear: boolean;
  disabled: boolean;
  onChange(clear: boolean): void;
}) {
  return (
    <div style={split}>
      <span>{label}</span>
      <Switch checked={clear} onCheckedChange={onChange} disabled={disabled}>
        <Switch.Content aria-label={label}>
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
        </Switch.Content>
      </Switch>
    </div>
  );
}

function EditableRows<Row extends ArgumentRow>({
  rows,
  busy,
  addLabel,
  removeLabel,
  newRow,
  onChange,
  fields,
}: {
  rows: readonly Row[];
  busy: boolean;
  addLabel: string;
  removeLabel: string;
  newRow(id: number): Row;
  onChange(rows: readonly Row[]): void;
  fields(row: Row, update: (row: Row) => void): ReactNode;
}) {
  const container = useRef<HTMLDivElement>(null);
  const add = useRef<HTMLButtonElement>(null);
  const nextFocus = useRef<number | "add" | undefined>(undefined);

  useLayoutEffect(() => {
    const target = nextFocus.current;
    nextFocus.current = undefined;
    if (target === undefined) return;
    if (target === "add") {
      add.current?.focus();
      return;
    }
    container.current
      ?.querySelector<HTMLElement>(
        `[data-entry="${target}"] :is(input, textarea)`,
      )
      ?.focus();
  }, [rows]);

  return (
    <div
      ref={container}
      style={{ display: "grid", gap: token.layout.labelGap, minWidth: 0 }}
    >
      {rows.map((row, index) => (
        <div key={row.id} data-entry={row.id} style={entry}>
          {fields(row, (value) =>
            onChange(
              rows.map((entry) => (entry.id === row.id ? value : entry)),
            ),
          )}
          <Tooltip>
            <Button
              disabled={busy}
              aria-label={removeLabel}
              onClick={() => {
                nextFocus.current =
                  rows[index + 1]?.id ?? rows[index - 1]?.id ?? "add";
                onChange(rows.filter((entry) => entry.id !== row.id));
              }}
              variant="ghost"
              isIconOnly
              size="sm"
            >
              <Icon glyph={X} size="sm" />
            </Button>
            <Tooltip.Content>{removeLabel}</Tooltip.Content>
          </Tooltip>
        </div>
      ))}
      <div>
        <Button
          ref={add}
          variant="ghost"
          size="sm"
          disabled={busy}
          onClick={() => {
            const id = (rows.at(-1)?.id ?? -1) + 1;
            nextFocus.current = id;
            onChange([...rows, newRow(id)]);
          }}
        >
          <Icon glyph={Plus} size="sm" />
          {addLabel}
        </Button>
      </div>
    </div>
  );
}

function CredentialRows({
  t,
  edit,
  field,
  busy,
  stored,
  onChange,
}: {
  t: Translate;
  edit: MCPServerEdit;
  field: "environment" | "headers";
  busy: boolean;
  stored: boolean;
  onChange(value: SecretEdit<readonly PairRow[]>): void;
}) {
  const id = useId();
  const isHeader = field === "headers";
  const key = isHeader ? "mcp.form.headers" : "mcp.form.env";
  const draft = edit.fields[field];
  const rows = draft.disposition === "replace" ? draft.value : [];
  const clear = draft.disposition === "clear";
  const invalid =
    edit.hasInvalidPairs(field) &&
    rows.some(({ name, value }) => name || value);
  const mustReplace = isHeader
    ? edit.headersNeedDisposition
    : edit.environmentNeedsDisposition;

  return (
    <FormGroup
      label={t(key)}
      aria-invalid={invalid || undefined}
      aria-describedby={invalid ? id : undefined}
    >
      {!clear && (
        <EditableRows
          rows={rows}
          busy={busy}
          addLabel={t(
            stored && draft.disposition === "preserve"
              ? "mcp.form.rows.replace"
              : `${key}.add`,
          )}
          removeLabel={t("mcp.form.rows.remove")}
          newRow={(id) => ({ id, name: "", value: "" })}
          onChange={(value) =>
            onChange(
              value.length ? { disposition: "replace", value } : PRESERVE,
            )
          }
          fields={(row, update) => (
            <div style={pair}>
              <Input
                required
                aria-label={t("mcp.form.rows.name")}
                placeholder={t("mcp.form.rows.name")}
                {...LITERAL_INPUT}
                value={row.name}
                onChange={(event) =>
                  update({ ...row, name: event.currentTarget.value })
                }
                readOnly={busy}
                aria-disabled={busy || undefined}
                spellCheck={false}
                autoCorrect="off"
                autoCapitalize="none"
                {...stylex.props(vocab.mono)}
              />
              {isHeader ? (
                <Input
                  type="password"
                  aria-label={t("mcp.form.rows.value")}
                  placeholder={t("mcp.form.rows.value")}
                  autoComplete="off"
                  {...LITERAL_INPUT}
                  value={row.value}
                  onChange={(event) =>
                    update({ ...row, value: event.currentTarget.value })
                  }
                  readOnly={busy}
                  aria-disabled={busy || undefined}
                  spellCheck={false}
                  autoCorrect="off"
                  autoCapitalize="none"
                  {...stylex.props(vocab.mono)}
                />
              ) : (
                <TextArea
                  rows={1}
                  style={entryArea}
                  aria-label={t("mcp.form.rows.value")}
                  placeholder={t("mcp.form.rows.value")}
                  {...LITERAL_INPUT}
                  value={row.value}
                  onChange={(event) =>
                    update({ ...row, value: event.currentTarget.value })
                  }
                  readOnly={busy}
                  aria-disabled={busy || undefined}
                  spellCheck={false}
                  autoCorrect="off"
                  autoCapitalize="none"
                  {...stylex.props(vocab.mono, vocab.autosize)}
                />
              )}
            </div>
          )}
        />
      )}
      <FieldIssue id={id} shown={invalid} message={t(`${key}.invalid`)} />
      {stored && (
        <ClearStoredSecret
          label={t(`${key}.clear`)}
          clear={clear}
          disabled={busy}
          onChange={(checked) => onChange(checked ? CLEAR : PRESERVE)}
        />
      )}
      {mustReplace && (
        <FieldWarning
          message={t(
            isHeader
              ? "mcp.form.headers.originChanged"
              : "mcp.form.env.targetChanged",
          )}
        />
      )}
    </FormGroup>
  );
}

export interface TransportFieldsProps {
  t: Translate;
  edit: MCPServerEdit;
  busy: boolean;
  firstField: RefObject<HTMLInputElement | null> | undefined;
  updateDraft<K extends keyof MCPServerFields>(
    key: K,
    value: MCPServerFields[K],
  ): void;
}

export function StdioFields({
  t,
  edit,
  busy,
  firstField,
  environmentStored,
  updateDraft,
}: TransportFieldsProps & { environmentStored: boolean }) {
  const draft = edit.fields;
  return (
    <>
      <FormRow>
        <FormField label={t("mcp.form.command.aria")}>
          <Input
            ref={firstField}
            type="text"
            required
            aria-label={t("mcp.form.command.aria")}
            {...LITERAL_INPUT}
            value={draft.command}
            onChange={(e) => updateDraft("command", e.target.value)}
            readOnly={busy}
            aria-disabled={busy || undefined}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            {...stylex.props(vocab.mono)}
          />
        </FormField>
        <FormField label={t("mcp.form.dir.aria")}>
          <Input
            type="text"
            aria-label={t("mcp.form.dir.aria")}
            {...LITERAL_INPUT}
            value={draft.dir}
            onChange={(e) => updateDraft("dir", e.target.value)}
            readOnly={busy}
            aria-disabled={busy || undefined}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            {...stylex.props(vocab.mono)}
          />
        </FormField>
      </FormRow>
      <FormGroup label={t("mcp.form.args")}>
        <EditableRows
          rows={draft.args}
          busy={busy}
          addLabel={t("mcp.form.args.add")}
          removeLabel={t("mcp.form.rows.remove")}
          newRow={(id) => ({ id, value: "" })}
          onChange={(value) => updateDraft("args", value)}
          fields={(row, update) => (
            <TextArea
              rows={1}
              style={entryArea}
              aria-label={t("mcp.form.args.value")}
              {...LITERAL_INPUT}
              value={row.value}
              onChange={(event) =>
                update({ ...row, value: event.currentTarget.value })
              }
              readOnly={busy}
              aria-disabled={busy || undefined}
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="none"
              {...stylex.props(vocab.mono, vocab.autosize)}
            />
          )}
        />
      </FormGroup>
      <CredentialRows
        t={t}
        edit={edit}
        field="environment"
        busy={busy}
        stored={environmentStored}
        onChange={(value) => updateDraft("environment", value)}
      />
    </>
  );
}

export function HttpFields({
  t,
  edit,
  busy,
  firstField,
  authorizationStored,
  headersStored,
  updateDraft,
}: TransportFieldsProps & {
  authorizationStored: boolean;
  headersStored: boolean;
}) {
  const draft = edit.fields;
  const authorization = draft.authorization;
  return (
    <>
      <FormField label={t("mcp.form.url.aria")}>
        <Input
          ref={firstField}
          type="text"
          required
          aria-label={t("mcp.form.url.aria")}
          {...LITERAL_INPUT}
          value={draft.url}
          onChange={(e) => updateDraft("url", e.target.value)}
          readOnly={busy}
          aria-disabled={busy || undefined}
          spellCheck={false}
          autoCorrect="off"
          autoCapitalize="none"
          {...stylex.props(vocab.mono)}
        />
      </FormField>
      <FormField label={t("mcp.form.auth.aria")}>
        <Input
          type="password"
          aria-label={t("mcp.form.auth.aria")}
          {...LITERAL_INPUT}
          autoComplete="off"
          value={
            authorization.disposition === "replace" ? authorization.value : ""
          }
          onChange={(event) => {
            const value = event.currentTarget.value;
            updateDraft(
              "authorization",
              value.trim() ? { disposition: "replace", value } : PRESERVE,
            );
          }}
          placeholder={t(
            authorizationStored
              ? "mcp.form.auth.keep"
              : "mcp.form.auth.placeholder",
          )}
          readOnly={busy}
          aria-disabled={busy || undefined}
        />
      </FormField>
      {authorizationStored && (
        <ClearStoredSecret
          label={t("mcp.form.auth.clear")}
          clear={authorization.disposition === "clear"}
          disabled={busy}
          onChange={(clear) =>
            updateDraft("authorization", clear ? CLEAR : PRESERVE)
          }
        />
      )}
      {edit.authorizationNeedsDisposition && (
        <FieldWarning message={t("mcp.form.auth.originChanged")} />
      )}
      <CredentialRows
        t={t}
        edit={edit}
        field="headers"
        busy={busy}
        stored={headersStored}
        onChange={(value) => updateDraft("headers", value)}
      />
    </>
  );
}
