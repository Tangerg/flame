import {
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  MAXIMUM_MCP_HANDSHAKE_MS,
  type MCPServerTarget,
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
  SegmentedControl,
  AlertDialog,
} from "@flame/ui";
import type { MCPServer } from "@flame/runtime-client/wire";
import { configured, configuredNames } from "./model";
import { LaunchPicker } from "./launch";
import { MCPServerEdit, type MCPServerFields } from "./draft";
import { MCPSettings, editorKey } from "./settings";
import { CommandFeedback } from "./feedback";
import {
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
  if (saving) return t("common.saving");
  return isEdit ? t("common.save") : t("mcp.add");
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
  const saving = state.commands.get(key)?.phase === "running";
  // Tool-policy work and an unanswered save lock the server too.
  const busy = settings.busy(key);
  const probing = state.probing.has(key);
  const writeBlocked = probing || (busy && !saving);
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
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (valid && !writeBlocked) void onSave();
        }}
        style={{ display: "contents" }}
      >
        <FormRow>
          <FormField label={t("mcp.form.name.aria")}>
            <Input
              ref={isEdit ? undefined : firstField}
              type="text"
              required
              {...LITERAL_INPUT}
              value={draft.name}
              disabled={isEdit || busy}
              onChange={(e) => updateDraft("name", e.target.value)}
            />
          </FormField>
          <FormGroup
            label={t("mcp.form.transport.aria")}
            error={edit.transportBlocked && t("mcp.form.clearFirst")}
          >
            <SegmentedControl
              disabled={busy}
              aria-label={t("mcp.form.transport.aria")}
              value={draft.transport}
              onValueChange={(value) => updateDraft("transport", value)}
            >
              <SegmentedControl.Item value="stdio">
                {t("mcp.transport.stdio")}
              </SegmentedControl.Item>
              <SegmentedControl.Item value="http">
                {t("mcp.transport.http")}
              </SegmentedControl.Item>
            </SegmentedControl>
          </FormGroup>
        </FormRow>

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
          <FormField
            label={t("mcp.form.timeout")}
            error={
              edit.handshakeMs === undefined &&
              t("mcp.form.timeout.invalid", {
                maximum: MAXIMUM_MCP_HANDSHAKE_MS,
              })
            }
          >
            <Input
              type="number"
              min={1}
              step={1}
              max={MAXIMUM_MCP_HANDSHAKE_MS}
              inputMode="numeric"
              value={draft.timeoutMs}
              onChange={(e) => updateDraft("timeoutMs", e.target.value)}
              disabled={busy}
            />
          </FormField>

          <FormField label={t("mcp.form.description.aria")}>
            <Input
              type="text"
              value={draft.description}
              onChange={(e) => updateDraft("description", e.target.value)}
              disabled={busy}
            />
          </FormField>
        </FormRow>

        <FormActions
          label={t(isEdit ? "common.save" : "mcp.add")}
          auxiliaryAction={
            isEdit && (
              <Button
                disabled={busy || probing}
                onClick={() => setDeleteTarget(edit.target)}
                variant="danger-soft"
                size="sm"
              >
                {t("common.delete")}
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
            disabled={!valid || busy}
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
            type="submit"
            disabled={!valid || writeBlocked}
            variant="primary"
            size="sm"
            isPending={saving}
          >
            {saveLabel(t, saving, isEdit)}
          </Button>
        </FormActions>
      </form>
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
                    {t("common.delete")}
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
