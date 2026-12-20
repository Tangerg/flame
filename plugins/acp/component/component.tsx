import { readDiff } from "@flame/runtime-client";
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import {
  bindOperations,
  failureText,
  contributionTopic,
  watchRuntimeTopics,
  type PluginComponentProps,
} from "@flame/component-sdk";
import {
  Button,
  FormActions,
  FormField,
  Metadata,
  Panel,
  PanelSection,
  PanelTitle,
  Select,
  TextArea,
  Input,
  ListBox,
} from "@flame/ui";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

const agents = "flame.acp/agents.v1";
const list = "flame.acp/list.v1";
const create = "flame.acp/create.v1";
const open = "flame.acp/open.v1";
const get = "flame.acp/get.v1";
const prompt = "flame.acp/prompt.v1";
const cancel = "flame.acp/cancel.v1";
const permission = "flame.acp/permission.v1";

type Session = MethodOutputs[typeof get];

const english = {
  title: "ACP sessions",
  agent: "Agent",
  create: "New native session",
  noList:
    "This agent does not list native sessions. Enter an original session ID or start a session.",
  directory: "Workspace directory",
  list: "Find native sessions",
  next: "Next results",
  nativeId: "Native session ID",
  open: "Open native session",
  connecting: "Reading the original session…",
  reconnect: "Reconnect",
  cancel: "Request cancellation",
  cancelPending: "Cancellation awaiting the original turn",
  offline: "Connection unavailable",
  unconfirmed: "Turn outcome is unconfirmed",
  approve: "Tool permission",
  progress: "Session activity",
  prompt: "Message",
  send: "Send",
  continue: "Continue in a new turn",
  retry: "Check original command",
  diff: "Read workspace diff",
  clean: "The workspace has no Git changes.",
  error: "ACP request failed.",
};
const chinese: typeof english = {
  title: "ACP 会话",
  agent: "Agent",
  create: "新建原生会话",
  noList: "此 Agent 无法列出原生会话。请输入原会话 ID，或新建会话。",
  directory: "工作目录",
  list: "查找原生会话",
  next: "下一页",
  nativeId: "原生会话 ID",
  open: "打开原生会话",
  connecting: "正在读取原会话…",
  reconnect: "重新连接",
  cancel: "请求取消",
  cancelPending: "正在等待原轮次确认取消",
  offline: "连接不可用",
  unconfirmed: "轮次结果待确认",
  approve: "工具权限",
  progress: "会话进度",
  prompt: "消息",
  send: "发送",
  continue: "开始新一轮",
  retry: "查询原命令",
  diff: "查看工作目录差异",
  clean: "工作目录没有 Git 改动。",
  error: "ACP 请求失败。",
};

export function ACPSessions({ context, locale }: PluginComponentProps) {
  const t = locale.startsWith("zh") ? chinese : english;
  const ops = useMemo(() => {
    if (!context.binding)
      throw new Error("ACP sessions require their own installation");
    return bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      {
        scope: "installation",
        reference: context.binding.installationId,
      },
    );
  }, [context]);
  const [directory, setDirectory] = useState(context.workspace?.hostPath ?? "");
  const [selectedAgentId, setAgentID] = useState<string>();
  const [catalog, setCatalog] = useState<MethodOutputs[typeof agents]>();
  const profiles = catalog?.agents ?? [];
  const agentID = selectedAgentId ?? catalog?.defaultAgentId ?? "";
  const [nativeId, setNativeId] = useState("");
  const [sessions, setSessions] = useState<MethodOutputs[typeof list]>();
  const [id, setID] = useState("");
  const [current, setCurrent] = useState<Session>();
  const [message, setMessage] = useState("");
  const [diff, setDiff] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [readError, setReadError] = useState("");
  useSyncExternalStore(ops.subscribeCommands, ops.commandsVersion);
  const originals = context.signal.aborted
    ? []
    : ops.commands(create, open, prompt, cancel, permission);

  useEffect(() => {
    const controller = new AbortController();
    void context
      .track((signal) =>
        ops.query(agents, {}, AbortSignal.any([signal, controller.signal])),
      )
      .then(
        (result) => {
          if (!controller.signal.aborted) setCatalog(result);
        },
        (error) => {
          if (!controller.signal.aborted)
            setError(failureText(error) ?? t.error);
        },
      );
    return () => controller.abort();
  }, [context, ops, t.error]);

  useEffect(
    () =>
      context.views?.subscribeTarget((value) => {
        if (/^[a-f0-9]{64}$/.test(value)) setID(value);
      }),
    [context.views],
  );
  useEffect(() => {
    if (!id) return;
    const subscription = new AbortController();
    const watching = AbortSignal.any([context.signal, subscription.signal]);
    let reader: AbortController | undefined;
    const read = () => {
      reader?.abort();
      const current = (reader = new AbortController());
      const reading = AbortSignal.any([watching, current.signal]);
      void context
        .track((signal) =>
          ops.query(get, { id }, AbortSignal.any([signal, reading])),
        )
        .then(
          (result) => {
            if (reading.aborted) return;
            setCurrent(result);
            setReadError("");
          },
          (cause) => {
            if (!reading.aborted) setReadError(failureText(cause) ?? t.error);
          },
        );
    };
    void context
      .track(() =>
        watchRuntimeTopics(
          context.runtime,
          { topics: [contributionTopic(context)] },
          watching,
          read,
        ),
      )
      .catch((cause) => {
        if (!watching.aborted) setReadError(failureText(cause) ?? t.error);
      });
    return () => {
      subscription.abort();
      reader?.abort();
    };
  }, [context, id, ops, t.error]);

  const active = current?.id === id ? current : undefined;
  const turn = active?.turn;
  const locked = busy || originals.some((entry) => entry.state === "active");
  async function find(cursor?: string) {
    setBusy(true);
    setError("");
    try {
      const page = await context.track((signal) =>
        ops.query(list, { cwd: directory, agentId: agentID, cursor }, signal),
      );
      setSessions(page);
    } catch (cause) {
      setError(failureText(cause) ?? t.error);
    } finally {
      setBusy(false);
    }
  }
  async function settle(command: Promise<Session>, origin?: HTMLElement) {
    setBusy(true);
    setError("");
    try {
      const accepted = await command;
      if (accepted.id !== id) {
        setCurrent(accepted);
        setID(accepted.id);
        setDiff(undefined);
        context.views?.open(context.component.componentId, accepted.id, origin);
      }
      setMessage("");
    } catch (cause) {
      setError(failureText(cause) ?? t.error);
    } finally {
      setBusy(false);
    }
  }
  function openSession(cwd: string, nativeId: string, origin?: HTMLElement) {
    void settle(
      context.track(() =>
        ops.command(open, { cwd, nativeId, agentId: agentID }),
      ),
      origin,
    );
  }
  async function showDiff(session: Session) {
    setError("");
    try {
      const { runtime } = context;
      const result = await context.track(async (signal) => {
        const { id: workspaceId } = await runtime.workspaces.resolve(
          { kind: "hostPath", path: session.cwd },
          signal,
        );
        const { comparison } = await runtime.changes.list(
          { workspaceId, mode: "all" },
          signal,
        );
        return readDiff(runtime, { comparison, format: "unified" }, signal);
      });
      setDiff(
        result.files
          .map(
            ({ change, text, reason }) =>
              text ?? `${change.path} (${reason})\n`,
          )
          .join(""),
      );
    } catch (cause) {
      setError(failureText(cause) ?? t.error);
    }
  }

  return (
    <Panel label={t.title} header={<PanelTitle>{t.title}</PanelTitle>}>
      <PanelSection title={t.open}>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (nativeId) openSession(directory, nativeId);
            else void find();
          }}
        >
          <FormField label={t.agent}>
            <Select
              value={agentID}
              disabled={locked || profiles.length === 0}
              onValueChange={(value) => {
                if (value === null) return;
                setAgentID(value);
                setSessions(undefined);
                setNativeId("");
              }}
              items={profiles.map((profile) => ({
                value: profile.id,
                label: profile.name,
              }))}
            >
              <Select.Trigger aria-label={t.agent}>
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
          </FormField>
          <FormField label={t.directory}>
            <Input
              value={directory}
              onChange={(event) => {
                setDirectory(event.target.value);
                setSessions(undefined);
              }}
              required
              disabled={busy}
            />
          </FormField>
          <FormField label={t.nativeId}>
            <Input
              value={nativeId}
              onChange={(event) => setNativeId(event.target.value)}
              disabled={busy}
            />
          </FormField>
          <FormActions label={t.open}>
            <Button
              type="button"
              disabled={locked || profiles.length === 0 || !directory.trim()}
              onClick={(event) =>
                void settle(
                  ops.command(create, {
                    cwd: directory,
                    agentId: agentID,
                  }),
                  event.currentTarget,
                )
              }
              variant="ghost"
              size="sm"
            >
              {t.create}
            </Button>
            <Button
              type="button"
              disabled={busy || !directory.trim()}
              onClick={() => void find()}
              variant="ghost"
              size="sm"
            >
              {t.list}
            </Button>
            <Button
              type="submit"
              disabled={locked || !directory.trim() || !nativeId}
              variant="ghost"
              size="sm"
            >
              {t.open}
            </Button>
          </FormActions>
        </form>
        {sessions && (
          <>
            <Metadata>
              {sessions.agent} · {sessions.machine}
            </Metadata>
            {!sessions.capabilities.list && <p>{t.noList}</p>}
            <ul>
              {sessions.rows.map((session) => (
                <li key={session.id}>
                  <Button
                    size="sm"
                    variant="ghost"
                    disabled={locked}
                    onClick={(event) =>
                      openSession(session.cwd, session.id, event.currentTarget)
                    }
                  >
                    {session.title || session.id}
                  </Button>
                </li>
              ))}
            </ul>
            {sessions.nextCursor && (
              <Button
                disabled={busy}
                onClick={() => void find(sessions.nextCursor)}
                variant="ghost"
                size="sm"
              >
                {t.next}
              </Button>
            )}
          </>
        )}
        {(error || readError) && <p role="alert">{error || readError}</p>}
        {originals.map(
          (entry) =>
            entry.state === "recoverable" && (
              <Button
                key={entry.idempotencyKey}
                disabled={locked}
                onClick={() => void settle(entry.recover())}
                variant="ghost"
                size="sm"
              >
                {t.retry}
              </Button>
            ),
        )}
        {id && !active && !readError && <p role="status">{t.connecting}</p>}
      </PanelSection>
      {active && (
        <PanelSection title={t.progress}>
          <Metadata>
            {active.agent} · {active.machine} · {active.cwd}
          </Metadata>
          <Metadata>{active.nativeId}</Metadata>
          <p role="status">
            {!active.connected && t.offline}
            {turn?.status === "unconfirmed" && <span> {t.unconfirmed}</span>}
            {turn?.cancelRequested && turn.status !== "finished" && (
              <span> {t.cancelPending}</span>
            )}
            {turn?.stopReason && <span> {turn.stopReason}</span>}
          </p>
          <FormActions label={t.progress}>
            {!active.connected && (
              <Button
                disabled={locked}
                onClick={() =>
                  void settle(ops.command(open, { id: active.id }))
                }
                variant="ghost"
                size="sm"
              >
                {t.reconnect}
              </Button>
            )}
            {turn && turn.status !== "finished" && (
              <Button
                disabled={locked || turn.cancelRequested}
                onClick={() =>
                  void settle(ops.command(cancel, { id, turnId: turn.id }))
                }
                variant="ghost"
                size="sm"
              >
                {t.cancel}
              </Button>
            )}
            <Button
              onClick={() => void showDiff(active)}
              variant="ghost"
              size="sm"
            >
              {t.diff}
            </Button>
          </FormActions>
          {diff !== undefined && <pre>{diff || t.clean}</pre>}
          {active.events.length > 0 && (
            <ol>
              {active.events.map((event, index) => (
                <li key={index}>
                  <Metadata>
                    {event.kind}
                    {event.status && ` · ${event.status}`}
                  </Metadata>{" "}
                  {event.text || event.toolId}
                </li>
              ))}
            </ol>
          )}
          {active.permissions
            .filter((item) => item.status !== "closed")
            .map((item) => (
              <section key={item.id} aria-label={t.approve}>
                <p>
                  {item.title} · {item.status}
                </p>
                {item.preview && <pre>{item.preview}</pre>}
                <FormActions label={t.approve}>
                  {item.options.map((option) => (
                    <Button
                      key={option.id}
                      disabled={
                        locked ||
                        !active.connected ||
                        item.status !== "requested" ||
                        turn?.cancelRequested
                      }
                      onClick={() =>
                        void settle(
                          ops.command(permission, {
                            id,
                            permissionId: item.id,
                            optionId: option.id,
                          }),
                        )
                      }
                      variant="ghost"
                      size="sm"
                    >
                      {option.name}
                    </Button>
                  ))}
                </FormActions>
              </section>
            ))}
          <form
            onSubmit={(event) => {
              event.preventDefault();
              void settle(
                ops.command(prompt, {
                  id,
                  previousTurn: turn?.id,
                  text: message,
                  continue: turn?.status === "unconfirmed",
                }),
              );
            }}
          >
            <FormField label={t.prompt}>
              <TextArea
                value={message}
                onChange={(event) => setMessage(event.target.value)}
              />
            </FormField>
            <FormActions label={t.prompt}>
              <Button
                type="submit"
                disabled={
                  locked ||
                  !message.trim() ||
                  !active.connected ||
                  turn?.status === "running"
                }
                variant="ghost"
              >
                {turn?.status === "unconfirmed" ? t.continue : t.send}
              </Button>
            </FormActions>
          </form>
        </PanelSection>
      )}
    </Panel>
  );
}
