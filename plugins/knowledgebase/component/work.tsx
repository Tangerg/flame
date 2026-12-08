import { useEffect, useRef, useState } from "react";
import {
  failureText,
  mutationSettlementIsUnknown,
  type ComponentContext,
  type Translate,
} from "@flame/component-sdk";
import { projectNumber } from "@frame/sdk/json";
import type { MutationPromise } from "@flame/runtime-client";
import {
  Button,
  Checkbox,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  PanelSection,
  Select,
  TextArea,
  Input,
  ListBox,
  Label,
} from "@flame/ui";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import { citationTarget, researchTarget, researchView } from "./researchTarget";
import type { ResearchOperations } from "./operations";
import { researchArtifacts } from "./pdfMaterial";

export const listWork = "flame.knowledgebase/list-work.v1";
export const readWork = "flame.knowledgebase/read-work.v1";
const acceptWork = "flame.knowledgebase/accept-work.v1";
type Work = MethodOutputs[typeof readWork];
type Receipt = MethodOutputs[typeof acceptWork];
type Claim = MethodOutputs["flame.knowledgebase/list-claims.v1"][number];
type ClaimVersion = MethodInputs[typeof acceptWork]["claims"][number];
type SelectedClaim = ClaimVersion & { statement?: string };
type WorkSelection = Pick<MethodInputs[typeof readWork], "id" | "revision">;

function sameClaimVersion(left: ClaimVersion, right: ClaimVersion): boolean {
  return (
    left.id === right.id && String(left.revision) === String(right.revision)
  );
}

const english = {
  title: "Research deliverables",
  refresh: "Revalidate",
  current: "Accepted",
  recheck: "Needs revalidation",
  method: "Method name",
  instructions: "Reusable procedure",
  name: "Work title",
  key: "Work ID",
  claims: "Accepted claims",
  claimRevision: "Revision",
  claimsChanged:
    "Selected claims changed. Remove the old revision or select the current one.",
  provider: "Deliverables installation",
  artifact: "Native document ID",
  revision: "Native revision ID",
  chart: "Chart element ID (optional)",
  accept: "Accept work",
  edit: "Update acceptance",
  reuse: "Reuse the method",
  pinned: "Open reviewed revision",
  latest: "Open latest editable deliverable",
  retry: "Check original command",
  error: "Unable to read or save research work.",
};
const chinese: typeof english = {
  title: "研究交付",
  refresh: "重新校验",
  current: "已验收",
  recheck: "待重新验收",
  method: "方法名称",
  instructions: "可复用步骤",
  name: "工作标题",
  key: "工作 ID",
  claims: "已接受的论断",
  claimRevision: "版本",
  claimsChanged: "所选论断已发生变化。请移除旧版本或选择当前版本。",
  provider: "成果交付安装",
  artifact: "原生文档 ID",
  revision: "原生版本 ID",
  chart: "图表元素 ID（可选）",
  accept: "验收工作",
  edit: "更新验收",
  reuse: "复用此方法",
  pinned: "打开已验收版本",
  latest: "打开最新可编辑交付",
  retry: "查询原命令",
  error: "无法读取或保存研究工作。",
};

const empty = {
  id: "",
  expectedRevision: 0,
  title: "",
  method: { name: "", instructions: "" },
  artifact: { installationId: "", id: "", revision: "", object: "" },
  claims: [] as SelectedClaim[],
};

export function WorkReview({
  operations,
  context,
  locale,
  translate,
  project,
  claims,
  refresh,
  selection,
}: {
  operations: ResearchOperations;
  context: ComponentContext;
  locale: string;
  translate: Translate;
  project: string;
  claims: Claim[] | undefined;
  refresh: number;
  selection?: WorkSelection;
}) {
  const t = locale.startsWith("zh") ? chinese : english;
  const [items, setItems] = useState<Receipt[]>([]);
  const [visible, setVisible] = useState<Work>();
  const [providers, setProviders] = useState<string[]>([]);
  const [draft, setDraft] = useState(empty);
  const [error, setError] = useState<string>();
  const [reload, setReload] = useState(0);
  const [busy, setBusy] = useState(false);
  const [recover, setRecover] = useState<MutationPromise<Receipt>>();
  const reviewed = useRef<HTMLElement>(null);
  useEffect(() => {
    if (
      selection &&
      visible?.id === selection.id &&
      (selection.revision === undefined ||
        projectNumber(visible.revision) === projectNumber(selection.revision))
    )
      reviewed.current?.scrollIntoView({ block: "nearest" });
  }, [selection, visible]);
  useEffect(() => {
    const owner = context.binding;
    if (!owner) return;
    const reader = new AbortController();
    void context
      .track((signal) =>
        context.runtime.plugins.resolveRequirements(
          {
            installationId: owner.installationId,
            digest: owner.digest,
            contribution: owner.contribution,
          },
          AbortSignal.any([reader.signal, signal]),
        ),
      )
      .then(
        (result) => {
          if (!reader.signal.aborted)
            setProviders(
              result.data
                .find((entry) => entry.id === researchArtifacts)
                ?.bindings.map((binding) => binding.installationId) ?? [],
            );
        },
        (cause) => {
          if (!reader.signal.aborted) setError(failureText(cause) ?? t.error);
        },
      );
    return () => reader.abort();
  }, [context, refresh, reload, t.error]);
  useEffect(() => {
    const reader = new AbortController();
    setVisible(undefined);
    void context
      .track((signal) => {
        const scope = AbortSignal.any([reader.signal, signal]);
        return Promise.all([
          operations.query(listWork, { project }, scope),
          selection
            ? operations.query(readWork, { project, ...selection }, scope)
            : Promise.resolve(undefined),
        ]);
      })
      .then(
        ([rows, work]) => {
          if (!reader.signal.aborted) {
            setItems(rows);
            setVisible(work);
          }
        },
        (cause) => {
          if (!reader.signal.aborted) setError(failureText(cause) ?? t.error);
        },
      );
    return () => reader.abort();
  }, [context, selection, operations, project, refresh, reload, t.error]);

  const currentClaims =
    claims?.filter((claim) => claim.state === "current") ?? [];
  const unavailableClaims = draft.claims.filter(
    (selected) =>
      !currentClaims.some((claim) => sameClaimVersion(claim, selected)),
  );
  const canSubmit =
    claims !== undefined &&
    providers.length > 0 &&
    draft.claims.length > 0 &&
    unavailableClaims.length === 0;
  function selectClaim(claim: SelectedClaim, checked: boolean) {
    setDraft((current) => {
      const remaining = current.claims.filter(
        (selected) => selected.id !== claim.id,
      );
      return {
        ...current,
        claims: checked ? [...remaining, claim] : remaining,
      };
    });
  }
  function claimLabel(claim: SelectedClaim): string {
    return `${claim.statement || claim.id} · ${t.claimRevision} ${claim.revision}`;
  }
  function openWork(work: Receipt, origin?: HTMLElement) {
    context.views?.open(
      researchView,
      researchTarget({
        project,
        work: work.id,
        revision: projectNumber(work.revision),
      }),
      origin,
    );
  }

  async function commit(command: MutationPromise<Receipt>) {
    setBusy(true);
    setError(undefined);
    try {
      const original = await command;
      setDraft(empty);
      setRecover(undefined);
      if (!context.signal.aborted) openWork(original);
    } catch (cause) {
      setError(failureText(cause) ?? t.error);
      setRecover(mutationSettlementIsUnknown(cause) ? command : undefined);
    } finally {
      setBusy(false);
    }
  }
  function openArtifact(work: Work, latest: boolean, origin: HTMLElement) {
    if (!work.artifact || !work.evidence) return;
    const { id: document, revision, object, installationId } = work.artifact;
    const target = JSON.stringify({
      document,
      revision: latest ? work.evidence.head : revision,
      object: latest && !work.evidence.objectAtHead ? undefined : object,
    });
    void context.views
      ?.openRelated?.(
        researchArtifacts,
        installationId,
        "deliverables",
        target,
        origin,
      )
      .catch((cause) => setError(failureText(cause) ?? t.error));
  }
  function editAcceptance(work: Work) {
    if (!work.artifact || !work.method || !work.evidence) return;
    setDraft({
      id: work.id,
      title: work.title,
      expectedRevision: projectNumber(work.revision),
      method: work.method,
      claims: work.claims.map(({ id, revision }) => ({ id, revision })),
      artifact: {
        ...work.artifact,
        revision: work.evidence.head ?? work.artifact.revision,
        object: work.evidence.objectAtHead ? (work.artifact.object ?? "") : "",
      },
    });
  }

  return (
    <PanelSection title={t.title}>
      {error && <p role="alert">{error}</p>}
      <FormActions label={t.title}>
        {items.map((item) => (
          <Button
            key={item.id}
            size="sm"
            variant={item.id === selection?.id ? "primary" : "ghost"}
            onClick={(event) => openWork(item, event.currentTarget)}
          >
            {item.id}
          </Button>
        ))}
        <Button
          onClick={() => {
            setError(undefined);
            setReload((value) => value + 1);
          }}
          variant="ghost"
          size="sm"
        >
          {t.refresh}
        </Button>
      </FormActions>
      {visible && (
        <section ref={reviewed}>
          <p>
            {visible.title || visible.id} ·{" "}
            {visible.state === "current" ? t.current : t.recheck}
          </p>
          <Metadata>
            {t.key} {visible.id} · v{String(visible.revision)}
          </Metadata>
          {visible.method && (
            <Metadata>
              {visible.method.name} · {visible.methodVersion}
            </Metadata>
          )}
          {visible.claims.map((claim) => (
            <div key={claim.id}>
              <p>
                {claim.statement || claim.id} · {translate(claim.state)}
              </p>
              {claim.evidence.map((item) => (
                <Button
                  key={JSON.stringify(item)}
                  size="sm"
                  variant="ghost"
                  onClick={(event) =>
                    context.views?.open(
                      researchView,
                      researchTarget(citationTarget(project, item)),
                      event.currentTarget,
                    )
                  }
                >
                  {item.title} · {String(item.page)} · {String(item.firstLine)}–
                  {String(item.lastLine)}
                </Button>
              ))}
            </div>
          ))}
          {visible.artifact && (
            <FormActions label={t.title}>
              <Button
                onClick={(event) =>
                  openArtifact(visible, false, event.currentTarget)
                }
                variant="ghost"
                size="sm"
              >
                {t.pinned}
              </Button>
              <Button
                onClick={(event) =>
                  openArtifact(visible, true, event.currentTarget)
                }
                variant="ghost"
                size="sm"
              >
                {t.latest}
              </Button>
              <Button
                disabled={
                  busy ||
                  !!recover ||
                  !items.some(
                    (item) =>
                      item.id === visible.id &&
                      projectNumber(item.revision) ===
                        projectNumber(visible.revision),
                  )
                }
                onClick={() => editAcceptance(visible)}
                variant="ghost"
                size="sm"
              >
                {t.edit}
              </Button>
            </FormActions>
          )}
          {visible.method && (
            <Button
              disabled={busy || !!recover}
              onClick={() => setDraft({ ...empty, method: visible.method! })}
              variant="ghost"
              size="sm"
            >
              {t.reuse}
            </Button>
          )}
        </section>
      )}
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (busy || recover || !canSubmit) return;
          void commit(
            operations.command(acceptWork, {
              project,
              id: draft.id.trim(),
              title: draft.title.trim(),
              expectedRevision: draft.expectedRevision,
              method: {
                name: draft.method.name.trim(),
                instructions: draft.method.instructions.trim(),
              },
              claims: draft.claims.map(({ id, revision }) => ({
                id,
                revision,
              })),
              artifact: {
                ...draft.artifact,
                installationId:
                  draft.artifact.installationId || providers[0] || "",
                id: draft.artifact.id.trim(),
                revision: draft.artifact.revision.trim(),
                object: draft.artifact.object.trim() || undefined,
              },
            }),
          );
        }}
      >
        <fieldset disabled={busy || !!recover}>
          <FormRow>
            <FormField label={t.key}>
              <Input
                required
                value={draft.id}
                disabled={draft.expectedRevision > 0}
                onChange={(event) =>
                  setDraft({ ...draft, id: event.target.value })
                }
              />
            </FormField>
            <FormField label={t.name}>
              <Input
                required
                value={draft.title}
                onChange={(event) =>
                  setDraft({ ...draft, title: event.target.value })
                }
              />
            </FormField>
          </FormRow>
          <FormField label={t.method}>
            <Input
              required
              value={draft.method.name}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  method: { ...draft.method, name: event.target.value },
                })
              }
            />
          </FormField>
          <FormField label={t.instructions}>
            <TextArea
              required
              value={draft.method.instructions}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  method: { ...draft.method, instructions: event.target.value },
                })
              }
            />
          </FormField>
          <fieldset>
            <legend>{t.claims}</legend>
            {claims !== undefined && unavailableClaims.length > 0 && (
              <p role="status">{t.claimsChanged}</p>
            )}
            {unavailableClaims.map((claim) => (
              <Checkbox
                key={claim.id}
                checked
                onCheckedChange={(checked) => selectClaim(claim, checked)}
              >
                <Checkbox.Content>
                  <Checkbox.Control>
                    <Checkbox.Indicator />
                  </Checkbox.Control>
                  <Label>{claimLabel(claim)}</Label>
                </Checkbox.Content>
              </Checkbox>
            ))}
            {currentClaims.map(({ id, revision, statement }) => {
              const choice = { id, revision, statement };
              return (
                <Checkbox
                  key={id}
                  checked={draft.claims.some((selected) =>
                    sameClaimVersion(selected, choice),
                  )}
                  onCheckedChange={(checked) => selectClaim(choice, checked)}
                >
                  <Checkbox.Content>
                    <Checkbox.Control>
                      <Checkbox.Indicator />
                    </Checkbox.Control>
                    <Label>{claimLabel(choice)}</Label>
                  </Checkbox.Content>
                </Checkbox>
              );
            })}
          </fieldset>
          {providers.length > 1 && (
            <FormField label={t.provider}>
              <Select
                value={draft.artifact.installationId || providers[0]}
                onValueChange={(installationId) =>
                  installationId !== null &&
                  setDraft({
                    ...draft,
                    artifact: { ...draft.artifact, installationId },
                  })
                }
                items={providers.map((id) => ({ value: id, label: id }))}
              >
                <Select.Trigger aria-label={t.provider}>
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
          )}
          <FormField label={t.artifact}>
            <Input
              required
              pattern="[a-f0-9]{64}"
              value={draft.artifact.id}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  artifact: { ...draft.artifact, id: event.target.value },
                })
              }
            />
          </FormField>
          <FormField label={t.revision}>
            <Input
              required
              pattern="[a-f0-9]{64}"
              value={draft.artifact.revision}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  artifact: { ...draft.artifact, revision: event.target.value },
                })
              }
            />
          </FormField>
          <FormField label={t.chart}>
            <Input
              value={draft.artifact.object}
              onChange={(event) =>
                setDraft({
                  ...draft,
                  artifact: { ...draft.artifact, object: event.target.value },
                })
              }
            />
          </FormField>
        </fieldset>
        <FormActions label={t.accept}>
          {recover ? (
            <Button
              type="button"
              onClick={() => void commit(recover.retry())}
              variant="ghost"
              isPending={busy}
            >
              {t.retry}
            </Button>
          ) : (
            <Button
              type="submit"
              disabled={!canSubmit}
              variant="ghost"
              isPending={busy}
            >
              {t.accept}
            </Button>
          )}
        </FormActions>
      </form>
    </PanelSection>
  );
}
