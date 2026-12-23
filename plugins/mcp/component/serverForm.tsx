import {
  useEffect,
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  MAXIMUM_MCP_HANDSHAKE_MS,
  type MCPServerTarget,
  type MCPTransport,
} from "@flame/runtime-client/wire";
import type { WorkbenchContext, Translate } from "@flame/component-sdk";
import {
  Button,
  FormActions,
  FormField,
  FormGroup,
  FormRow,
  isImeKey,
  RecordForm,
  Input,
  ToggleButtonGroup,
  ToggleButton,
  AlertDialog,
} from "@flame/ui";
import type { MCPServer } from "@flame/runtime-client/wire";
import { configured, configuredNames } from "./model";
import { LaunchPicker } from "./launch";
import { MCPServerEdit, type MCPServerFields } from "./draft";
import { MCPSettings, editorKey } from "./settings";
import { CommandFeedback } from "./feedback";
import {
  FieldIssue,
  HttpFields,
  LITERAL_INPUT,
  StdioFields,
  type TransportFieldsProps,
} from "./transportFields";

interface Props {
  context: WorkbenchContext;
  settings: MCPSettings;
  t: Translate;
  server?: MCPServer;
  returnFocus: HTMLElement;
  onDone(): void;
  onCancel(): void;
}

function saveLabel(t: Translate, saving: boolean, isEdit: boolean): string {
  if (saving) return t("mcp.saving");
  return isEdit ? t("mcp.save") : t("mcp.add");
}

// Each transport edits its own fields; stored secrets stay masked until replaced.
function ServerTransportFields({
  t,
  edit,
  busy,
  firstField,
  stored,
  updateDraft,
}: TransportFieldsProps & { stored: ReturnType<typeof storedSecrets> }) {
  if (edit.fields.transport === "stdio")
    return (
      <StdioFields
        t={t}
        edit={edit}
        busy={busy}
        firstField={firstField}
        environmentStored={stored.environment}
        updateDraft={updateDraft}
      />
    );
  return (
    <HttpFields
      t={t}
      edit={edit}
      busy={busy}
      firstField={firstField}
      authorizationStored={stored.authorization}
      headersStored={stored.headers}
      updateDraft={updateDraft}
    />
  );
}

export function ServerForm({
  context,
  settings,
  t,
  server,
  returnFocus,
  onDone,
  onCancel,
}: Props) {
  const state = useSyncExternalStore(settings.subscribe, settings.getSnapshot);
  const key = editorKey(server?.id);
  const edit = state.drafts.get(key) ?? MCPServerEdit.of(server);
  const draft = edit.fields;
  const isEdit = server !== undefined;
  const loadPrograms = useEffectEvent(() => settings.readLaunch(context));
  useEffect(() => {
    if (draft.transport === "stdio") loadPrograms();
  }, [draft.transport, settings, context.signal]);
  const firstField = useRef<HTMLInputElement>(null);
  const form = useRef<HTMLDivElement>(null);
  const close = (complete: () => void) => {
    const root = form.current;
    if (root?.contains(root.ownerDocument.activeElement)) {
      returnFocus.focus({ preventScroll: true });
      if (root.ownerDocument.activeElement === returnFocus)
        returnFocus.scrollIntoView({
          block: "nearest",
          inline: "nearest",
          behavior: "instant",
        });
    }
    complete();
  };
  const presented = useRef(false);
  useLayoutEffect(() => {
    presented.current = true;
    firstField.current?.focus();
    return () => {
      presented.current = false;
    };
  }, []);
  const timeoutInvalid = edit.handshakeMs === undefined;
  const timeoutErrorId = useId();
  const panelId = useId();
  const busy = settings.busy(key);
  // Tool-policy work locks this server without being a form submission.
  const saving = state.commands.has(key);
  const blocked = busy && !saving;
  const probing = state.probing.has(key);
  const writeBlocked = blocked || probing;
  const [deleteTarget, setDeleteTarget] = useState<MCPServerTarget>();
  const cancel = () => {
    settings.discardDraft(context, key);
    close(onCancel);
  };
  const updateDraft = <K extends keyof MCPServerFields>(
    key: K,
    value: MCPServerFields[K],
  ) =>
    settings.edit(context, editorKey(edit.original?.id), edit.with(key, value));
  const valid = edit.isValid;
  const onSave = async () => {
    if ((await settings.save(context, edit)) && presented.current)
      close(onDone);
  };
  const onTest = () => settings.test(context, key, edit);
  const onDelete = async (target: MCPServerTarget) => {
    setDeleteTarget(undefined);
    if ((await settings.remove(context, target)) && presented.current)
      close(onDone);
  };
  return (
    <RecordForm
      ref={form}
      onKeyDown={(event) => {
        // Keyboard events from the Delete portal also bubble through this React handler.
        if (
          event.key !== "Escape" ||
          event.defaultPrevented ||
          isImeKey(event.nativeEvent) ||
          !event.currentTarget.contains(event.target as Node)
        )
          return;
        event.preventDefault();
        event.stopPropagation();
        cancel();
      }}
    >
      <FormRow>
        <FormField label={t("mcp.form.name.aria")}>
          <Input
            ref={isEdit ? undefined : firstField}
            type="text"
            required
            aria-label={t("mcp.form.name.aria")}
            {...LITERAL_INPUT}
            value={draft.name}
            disabled={isEdit}
            onChange={(e) => updateDraft("name", e.target.value)}
            readOnly={busy}
            aria-disabled={busy || undefined}
          />
        </FormField>
        <FormGroup label={t("mcp.form.transport.aria")}>
          <ToggleButtonGroup
            disabled={busy}
            aria-label={t("mcp.form.transport.aria")}
            disallowEmptySelection
            value={[draft.transport]}
            onValueChange={([value]) =>
              value !== undefined && updateDraft("transport", value)
            }
          >
            <ToggleButton value="stdio">
              {t("mcp.transport.stdio")}
            </ToggleButton>
            <ToggleButton value="http">{t("mcp.transport.http")}</ToggleButton>
          </ToggleButtonGroup>
        </FormGroup>
      </FormRow>

      {edit.transportBlocked && (
        <FieldIssue shown id={panelId} message={t("mcp.form.clearFirst")} />
      )}
      {draft.transport === "stdio" && (
        <LaunchPicker
          context={context}
          settings={settings}
          t={t}
          busy={busy}
          selection={draft}
          onChange={(selection) => {
            settings.edit(
              context,
              key,
              edit
                .with("executable", selection.executable)
                .with("workspaceId", selection.workspaceId ?? ""),
            );
          }}
        />
      )}
      <ServerTransportFields
        t={t}
        edit={edit}
        busy={busy}
        firstField={isEdit ? firstField : undefined}
        stored={storedSecrets(edit.original)}
        updateDraft={updateDraft}
      />

      <FormRow>
        <FormField label={t("mcp.form.timeout")}>
          <Input
            type="number"
            min={1}
            step={1}
            max={MAXIMUM_MCP_HANDSHAKE_MS}
            inputMode="numeric"
            aria-describedby={timeoutInvalid ? timeoutErrorId : undefined}
            aria-label={t("mcp.form.timeout")}
            value={draft.timeoutMs}
            onChange={(e) => updateDraft("timeoutMs", e.target.value)}

            aria-invalid={timeoutInvalid || undefined}
            readOnly={busy}
            aria-disabled={busy || undefined}
          />
          <FieldIssue
            id={timeoutErrorId}
            shown={timeoutInvalid}
            message={t("mcp.form.timeout.invalid", {
              maximum: MAXIMUM_MCP_HANDSHAKE_MS,
            })}
          />
        </FormField>

        <FormField label={t("mcp.form.description.aria")}>
          <Input
            type="text"
            aria-label={t("mcp.form.description.aria")}
            value={draft.description}
            onChange={(e) => updateDraft("description", e.target.value)}
            readOnly={busy}
            aria-disabled={busy || undefined}
          />
        </FormField>
      </FormRow>

      <FormActions
        label={t(isEdit ? "mcp.save" : "mcp.add")}
        auxiliaryAction={
          isEdit && (
            <Button
              disabled={writeBlocked || saving}
              onClick={() => setDeleteTarget(edit.target)}
              variant="danger-soft"
              size="sm"
            >
              {t("mcp.delete")}
            </Button>
          )
        }
        feedback={
          <CommandFeedback
            context={context}
            settings={settings}
            resource={key}
            t={t}
            onSettled={() => {
              if (presented.current) close(onDone);
            }}
          />
        }
      >
        <Button
          disabled={!valid || blocked || saving}
          onClick={() => void onTest()}
          variant="outline"
          size="sm"
          isPending={probing}
        >
          {probing ? t("mcp.testing") : t("mcp.test")}
        </Button>
        <Button variant="ghost" size="sm" onClick={cancel}>
          {t("common.cancel")}
        </Button>
        <Button
          disabled={!valid || writeBlocked}
          onClick={() => void onSave()}
          variant="primary"
          size="sm"
          isPending={saving}
        >
          {saveLabel(t, saving, isEdit)}
        </Button>
      </FormActions>
      {server && (
        <AlertDialog
          open={deleteTarget !== undefined}
          onOpenChange={(open) => {
            if (!open) setDeleteTarget(undefined);
          }}
        >
          <AlertDialog.Backdrop>
            <AlertDialog.Container size="sm">
              <AlertDialog.Dialog>
                <AlertDialog.Header>
                  <AlertDialog.Icon status="danger" />
                  <AlertDialog.Heading>
                    {t("mcp.delete.title")}
                  </AlertDialog.Heading>
                </AlertDialog.Header>
                <AlertDialog.Body>
                  <AlertDialog.Description>
                    {t("mcp.delete.body", { server: server.name })}
                  </AlertDialog.Description>
                </AlertDialog.Body>
                <AlertDialog.Footer>
                  <Button
                    variant="tertiary"
                    onClick={() => setDeleteTarget(undefined)}
                  >
                    {t("common.cancel")}
                  </Button>
                  <Button
                    disabled={writeBlocked}
                    onClick={() => {
                      if (deleteTarget) void onDelete(deleteTarget);
                    }}
                    variant="danger"
                    isPending={saving}
                  >
                    {t("mcp.delete")}
                  </Button>
                </AlertDialog.Footer>
              </AlertDialog.Dialog>
            </AlertDialog.Container>
          </AlertDialog.Backdrop>
        </AlertDialog>
      )}
    </RecordForm>
  );
}

function storedSecrets(server: MCPServer | undefined) {
  const stored = configured(server);
  return {
    authorization: stored.authorization,
    headers: configuredNames(stored.headers).length > 0,
    environment: configuredNames(stored.environment).length > 0,
  };
}
