import * as stylex from "@stylexjs/stylex";
import {
  type CSSProperties,
  type ReactNode,
  useLayoutEffect,
  useRef,
} from "react";
import { Plus, X } from "@flame/icons/react";
import * as token from "@flame/ui/tokens.stylex";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import {
  Button,
  FormField,
  FormGroup,
  Icon,
  Input,
  TextArea,
  Tooltip,
  vocab,
} from "@flame/ui";
import {
  MCPServerEdit,
  type ArgumentRow,
  type MCPServerFields,
  type PairField,
  type PairRow,
} from "./draft";
import { LaunchPicker } from "./launch";
import { storedSecrets } from "./model";
import type { MCPSettings } from "./settings";

const entry = {
  display: "grid",
  gridTemplateColumns: "minmax(0, 1fr) auto",
  gap: token.layout.controlGap,
  alignItems: "start",
} as const;

const pair = {
  ...entry,
  gridTemplateColumns: "minmax(0, 2fr) minmax(0, 3fr)",
} as const;

const launch = {
  display: "flex",
  alignItems: "center",
  justifyContent: "space-between",
  gap: token.layout.contentGap,
} as const;

// The add button's text starts where the rows start.
const hanging = { "--ghost-hang": 1 } as CSSProperties;

export const LITERAL_INPUT = {
  autoCapitalize: "none",
  autoCorrect: "off",
  spellCheck: false,
} as const;

function EditableRows<Row extends ArgumentRow | PairRow>({
  rows,
  disabled,
  addLabel,
  removeLabel,
  newRow,
  onChange,
  fields,
}: {
  rows: readonly Row[];
  disabled: boolean;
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
        `[data-entry="${target}"] :is(input, textarea):not([readonly])`,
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
          <Tooltip.Button
            disabled={disabled}
            aria-label={removeLabel}
            onClick={() => {
              nextFocus.current =
                rows[index + 1]?.id ?? rows[index - 1]?.id ?? "add";
              onChange(rows.filter((entry) => entry.id !== row.id));
            }}
            variant="ghost"
            isIconOnly
          >
            <Icon glyph={X} />
          </Tooltip.Button>
        </div>
      ))}
      <div style={hanging}>
        <Button
          ref={add}
          variant="ghost"
          size="sm"
          disabled={disabled}
          onClick={() => {
            const id = Math.max(-1, ...rows.map((row) => row.id)) + 1;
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

export interface ConnectionFieldsProps {
  t: Translate;
  edit: MCPServerEdit;
  disabled: boolean;
  messageOf(field: keyof MCPServerFields): { error?: string; hint?: string };
  enter(change: Partial<MCPServerFields>): void;
}

function PairRows({
  field,
  t,
  edit,
  disabled,
  messageOf,
  enter,
}: ConnectionFieldsProps & { field: PairField }) {
  const message = messageOf(field);
  const problem = message.error ? edit.problems[field] : undefined;
  const isAbout = (row: PairRow) => problem?.rows?.includes(row.id) === true;
  const isAboutValues = problem?.kind === "retargeted";
  return (
    <FormGroup label={t(`mcp.form.${field}`)} {...message}>
      <EditableRows
        rows={edit.fields[field]}
        disabled={disabled}
        addLabel={t(`mcp.form.${field}.add`)}
        removeLabel={t("mcp.form.rows.remove")}
        newRow={(id): PairRow => ({ id, name: "", value: "" })}
        onChange={(rows) => enter({ [field]: rows })}
        fields={(row, update) => {
          const value = {
            "aria-label": t("mcp.form.rows.value"),
            "aria-invalid": isAboutValues && isAbout(row),
            placeholder: t(
              row.isStored && edit.keepsStored
                ? "mcp.form.secret.stored"
                : "mcp.form.rows.value",
            ),
            ...LITERAL_INPUT,
            value: row.value ?? "",
            disabled,
            ...stylex.props(vocab.mono),
          };
          const write = (text: string) =>
            update({
              ...row,
              value: text || (row.isStored ? undefined : ""),
            });
          return (
            <div style={pair}>
              <Input
                aria-label={t("mcp.form.rows.name")}
                aria-invalid={!isAboutValues && isAbout(row)}
                placeholder={t("mcp.form.rows.name")}
                {...LITERAL_INPUT}
                value={row.name}
                readOnly={row.isStored}
                onChange={(event) =>
                  update({ ...row, name: event.currentTarget.value })
                }
                disabled={disabled}
                {...stylex.props(vocab.mono)}
              />
              {field === "headers" ? (
                <Input
                  type="password"
                  autoComplete="off"
                  {...value}
                  onChange={(event) => write(event.currentTarget.value)}
                />
              ) : (
                <TextArea
                  rows={1}
                  {...value}
                  onChange={(event) => write(event.currentTarget.value)}
                />
              )}
            </div>
          );
        }}
      />
    </FormGroup>
  );
}

export function HttpFields(props: ConnectionFieldsProps) {
  const { t, edit, disabled, messageOf, enter } = props;
  const { url, authorization } = edit.fields;
  const isStored = storedSecrets(edit.original).authorization;
  const isRemoved = isStored && authorization === "";
  const placeholder = isRemoved
    ? t("mcp.form.secret.removed")
    : isStored && edit.keepsStored
      ? t("mcp.form.secret.stored")
      : "Bearer …";
  return (
    <>
      <FormField label={t("mcp.form.url")} {...messageOf("url")}>
        <Input
          inputMode="url"
          placeholder="https://example.com/mcp"
          {...LITERAL_INPUT}
          value={url}
          onChange={(event) => enter({ url: event.currentTarget.value })}
          disabled={disabled}
          {...stylex.props(vocab.mono)}
        />
      </FormField>
      <FormField
        label={t("mcp.form.authorization")}
        {...messageOf("authorization")}
        action={
          isStored && (
            <Button
              variant="ghost"
              disabled={disabled}
              onClick={() =>
                enter({ authorization: isRemoved ? undefined : "" })
              }
            >
              {t(isRemoved ? "mcp.form.secret.keep" : "mcp.form.secret.remove")}
            </Button>
          )
        }
      >
        <Input
          type="password"
          {...LITERAL_INPUT}
          autoComplete="off"
          value={authorization ?? ""}
          onChange={(event) =>
            enter({
              authorization:
                event.currentTarget.value || (isStored ? undefined : ""),
            })
          }
          placeholder={placeholder}
          disabled={disabled}
          {...stylex.props(vocab.mono)}
        />
      </FormField>
      <PairRows field="headers" {...props} />
    </>
  );
}

export function ProcessFields({
  context,
  settings,
  ...props
}: ConnectionFieldsProps & {
  context: WorkbenchContext;
  settings: MCPSettings;
}) {
  const { t, edit, disabled, messageOf, enter } = props;
  const { executable, workspaceId, args } = edit.fields;
  const saved = edit.original && MCPServerEdit.of(edit.original).fields;
  return (
    <>
      {saved && (
        <FormGroup
          label={t("mcp.form.launch")}
          hint={t(args ? "mcp.form.launch.replaced" : "mcp.form.launch.hidden")}
        >
          <div style={launch}>
            <span {...stylex.props(vocab.mono)}>{saved.executable?.label}</span>
            <Button
              variant="tertiary"
              size="sm"
              disabled={disabled}
              onClick={() =>
                enter(
                  args
                    ? {
                        executable: saved.executable,
                        workspaceId: saved.workspaceId,
                        args: undefined,
                        environment: saved.environment,
                      }
                    : { args: [] },
                )
              }
            >
              {t(args ? "mcp.form.launch.keep" : "mcp.form.launch.change")}
            </Button>
          </div>
        </FormGroup>
      )}
      {args && (
        <>
          <LaunchPicker
            context={context}
            settings={settings}
            t={t}
            disabled={disabled}
            error={messageOf("executable").error}
            selection={{ executable, workspaceId }}
            onChange={(selection) =>
              enter({
                executable: selection.executable,
                workspaceId: selection.workspaceId ?? "",
              })
            }
          />
          <FormGroup label={t("mcp.form.args")}>
            <EditableRows
              rows={args}
              disabled={disabled}
              addLabel={t("mcp.form.args.add")}
              removeLabel={t("mcp.form.rows.remove")}
              newRow={(id): ArgumentRow => ({ id, value: "" })}
              onChange={(rows) => enter({ args: rows })}
              fields={(row, update) => (
                <TextArea
                  rows={1}
                  aria-label={t("mcp.form.args.value")}
                  {...LITERAL_INPUT}
                  value={row.value}
                  onChange={(event) =>
                    update({ ...row, value: event.currentTarget.value })
                  }
                  disabled={disabled}
                  {...stylex.props(vocab.mono)}
                />
              )}
            />
          </FormGroup>
          <PairRows field="environment" {...props} />
        </>
      )}
    </>
  );
}
