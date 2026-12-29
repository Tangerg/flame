import * as stylex from "@stylexjs/stylex";
import * as token from "@flame/ui/tokens.stylex";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import {
  Button,
  FieldList,
  FormField,
  FormGroup,
  Input,
  SecretField,
  TextArea,
  vocab,
} from "@flame/ui";
import {
  MCPServerEdit,
  type MCPServerFields,
  type PairField,
  type PairRow,
} from "./draft";
import { LaunchPicker } from "./launch";
import { storedSecrets } from "./model";
import type { MCPSettings } from "./settings";

const launch = {
  display: "flex",
  alignItems: "center",
  justifyContent: "space-between",
  gap: token.layout.contentGap,
} as const;

export const LITERAL_INPUT = {
  autoCapitalize: "none",
  autoCorrect: "off",
  spellCheck: false,
} as const;

function nextId(rows: readonly { id: number }[]) {
  return Math.max(-1, ...rows.map((row) => row.id)) + 1;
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
  const rows = edit.fields[field];
  const message = messageOf(field);
  const problem = message.error ? edit.problems[field] : undefined;
  const isAbout = (row: PairRow) => problem?.rows?.includes(row.id) === true;
  const isAboutValues = problem?.kind === "retargeted";
  return (
    <FormGroup label={t(`mcp.form.${field}`)} {...message}>
      <FieldList
        rows={rows}
        paired
        rowKey={(row) => row.id}
        disabled={disabled}
        addLabel={t(`mcp.form.${field}.add`)}
        removeLabel={(position) => t("mcp.form.rows.remove", { position })}
        createRow={() => ({ id: nextId(rows), name: "", value: "" })}
        onRowsChange={(rows) => enter({ [field]: rows })}
      >
        {(row, update) => {
          const value = {
            "aria-label": t("mcp.form.rows.value"),
            "aria-invalid": isAboutValues && isAbout(row),
            placeholder: t(
              row.isStored && edit.keepsStored
                ? "mcp.form.secret.stored"
                : "mcp.form.rows.value",
            ),
            value: row.value ?? "",
            disabled,
          };
          const write = (text: string) =>
            update({
              ...row,
              value: text || (row.isStored ? undefined : ""),
            });
          return (
            <>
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
                <SecretField
                  showLabel={t("common.secret.show")}
                  hideLabel={t("common.secret.hide")}
                  {...value}
                  onChange={(event) => write(event.currentTarget.value)}
                />
              ) : (
                <TextArea
                  rows={1}
                  {...value}
                  {...LITERAL_INPUT}
                  {...stylex.props(vocab.mono)}
                  onChange={(event) => write(event.currentTarget.value)}
                />
              )}
            </>
          );
        }}
      </FieldList>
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
        <SecretField
          showLabel={t("common.secret.show")}
          hideLabel={t("common.secret.hide")}
          value={authorization ?? ""}
          onChange={(event) =>
            enter({
              authorization:
                event.currentTarget.value || (isStored ? undefined : ""),
            })
          }
          placeholder={placeholder}
          disabled={disabled}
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
            <FieldList
              rows={args}
              rowKey={(row) => row.id}
              disabled={disabled}
              addLabel={t("mcp.form.args.add")}
              removeLabel={(position) =>
                t("mcp.form.rows.remove", { position })
              }
              createRow={() => ({ id: nextId(args), value: "" })}
              onRowsChange={(rows) => enter({ args: rows })}
            >
              {(row, update) => (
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
            </FieldList>
          </FormGroup>
          <PairRows field="environment" {...props} />
        </>
      )}
    </>
  );
}
