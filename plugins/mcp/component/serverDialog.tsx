import { useState, useSyncExternalStore } from "react";
import {
  failureText,
  isErrorType,
  type Translate,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  MAXIMUM_MCP_HANDSHAKE_MS,
  type MCPServer,
} from "@flame/runtime-client/wire";
import {
  FormDialog,
  FormField,
  FormRow,
  Input,
  QuantityField,
  SegmentedControl,
  type FormDialogProps,
} from "@flame/ui";
import {
  HttpFields,
  LITERAL_INPUT,
  ProcessFields,
  type ConnectionFieldsProps,
} from "./connectionFields";
import { MCPServerEdit, type MCPServerFields } from "./draft";
import { CommandFeedback } from "./feedback";
import { ADD, type MCPSettings, serverKey } from "./settings";

const SECOND = 1000;

const REFUSED_FIELDS = [
  ["server_exists", "name"],
  ["endpoint_forbidden", "url"],
  ["launch_forbidden", "executable"],
] as const;

export function ServerDialog({
  context,
  settings,
  locale,
  editing,
  finalFocus,
  t,
  onDone,
  onClose,
}: {
  context: WorkbenchContext;
  settings: MCPSettings;
  locale: string;
  /** The one to edit. Without it the dialog adds one. */
  editing?: { server: MCPServer; latest: MCPServer | undefined };
  finalFocus: FormDialogProps["finalFocus"];
  t: Translate;
  onDone(): void;
  onClose(): void;
}) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const [attempted, setAttempted] = useState(false);
  const server = editing?.server;
  const key = server ? serverKey(server.name) : ADD;
  const edit = state.drafts.get(key) ?? MCPServerEdit.of(server);
  const { fields, problems } = edit;
  const isBusy = settings.busy(key);
  const changed =
    !isBusy && editing && editing.latest?.version !== edit.original?.version;
  const review = changed && editing.latest && edit.onto(editing.latest);

  const feedback = state.feedback.get(key);
  const refusal = feedback?.kind === "error" ? feedback.error : undefined;
  const refusedField = REFUSED_FIELDS.find(
    ([type, field]) =>
      isErrorType(refusal, type) &&
      // Launch settings that stand have no field here.
      (field !== "executable" || fields.args),
  )?.[1];

  const field: ConnectionFieldsProps = {
    t,
    edit,
    disabled: isBusy,
    enter: (change) => settings.edit(context, key, edit.with(change)),
    messageOf(name) {
      const kind = problems[name]?.kind;
      if (!kind) {
        return name === refusedField ? { error: failureText(refusal, t) } : {};
      }
      const message = t(`mcp.form.${name}.${kind}`);
      if (attempted || kind === "invalid") return { error: message };
      return kind === "retargeted" ? { hint: message } : {};
    },
  };

  function attempt(send: () => void) {
    if (edit.isValid) {
      send();
    } else {
      setAttempted(true);
    }
  }

  async function save() {
    if (await settings.save(context, edit)) onDone();
  }

  const text = (name: "name" | "description") => ({
    value: fields[name],
    disabled: isBusy,
    onChange: ({ currentTarget }: { currentTarget: HTMLInputElement }) =>
      field.enter({ [name]: currentTarget.value } as Partial<MCPServerFields>),
  });

  return (
    <FormDialog
      open
      size="lg"
      title={server ? t("mcp.edit", { server: server.name }) : t("mcp.add")}
      invalidated={
        changed &&
        !review &&
        t(editing.latest ? "mcp.refused.connection" : "common.confirmRemoved")
      }
      description={review && t("mcp.refused.changed")}
      feedback={
        !review &&
        !refusedField && (
          <CommandFeedback
            context={context}
            settings={settings}
            resource={key}
            t={t}
            onSettled={onDone}
          />
        )
      }
      submitLabel={t(
        review ? "mcp.review" : server ? "common.save" : "mcp.add",
      )}
      cancelLabel={t("common.cancel")}
      secondaryAction={{
        label: t("mcp.test"),
        onClick: () => attempt(() => void settings.test(context, key, edit)),
        isPending: state.probing.has(key),
        disabled: isBusy || !!changed,
      }}
      isPending={state.commands.get(key)?.phase === "running"}
      disabled={isBusy}
      finalFocus={finalFocus}
      onSubmit={() => {
        if (review) {
          settings.edit(context, key, review);
        } else {
          attempt(() => void save());
        }
      }}
      onClose={() => {
        settings.discardDraft(context, key);
        onClose();
      }}
    >
      {!server && (
        <FormRow>
          <FormField label={t("mcp.form.name")} {...field.messageOf("name")}>
            <Input
              placeholder="my-server"
              {...LITERAL_INPUT}
              {...text("name")}
            />
          </FormField>
          <FormField label={t("mcp.form.transport")}>
            <SegmentedControl
              value={fields.transport}
              disabled={isBusy}
              onValueChange={(transport) => field.enter({ transport })}
              options={[
                { value: "http", label: t("mcp.transport.http") },
                { value: "stdio", label: t("mcp.transport.stdio") },
              ]}
            />
          </FormField>
        </FormRow>
      )}
      {fields.transport === "http" ? (
        <HttpFields {...field} />
      ) : (
        <ProcessFields context={context} settings={settings} {...field} />
      )}
      <FormRow>
        <FormField label={t("mcp.form.description")}>
          <Input {...text("description")} />
        </FormField>
        <QuantityField
          label={t("mcp.form.handshakeMs")}
          {...field.messageOf("handshakeMs")}
          locale={locale}
          decimalPlaces={3}
          invalidMessage={t("mcp.form.handshakeMs.invalid", {
            max: MAXIMUM_MCP_HANDSHAKE_MS / SECOND,
          })}
          value={
            fields.handshakeMs === null ? null : fields.handshakeMs / SECOND
          }
          onValueChange={(seconds) =>
            field.enter({
              handshakeMs:
                seconds === null ? null : Math.round(seconds * SECOND),
            })
          }
          decreaseLabel={t("mcp.form.handshakeMs.decrease")}
          increaseLabel={t("mcp.form.handshakeMs.increase")}
          min={1 / SECOND}
          max={MAXIMUM_MCP_HANDSHAKE_MS / SECOND}
          disabled={isBusy}
        />
      </FormRow>
    </FormDialog>
  );
}
