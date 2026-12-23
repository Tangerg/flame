import { handoffFocus } from "@flame/ui";
import {
  useCallback,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  mutationSettlementIsUnknown,
  isErrorType,
  failureText as failure,
  type WorkbenchContext,
  useTranslator,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import { type MutationPromise } from "@flame/runtime-client";
import {
  type ManagedSkill,
  type Publication,
  type SkillProposal,
} from "@flame/runtime-client/wire";

import { useSkillSearch } from "./useSkillSearch";
import {
  type SkillSnapshot,
  type SkillRecord,
  type Target,
  type Read,
  type OpenedDocument,
  type CatalogReturn,
  type Command,
  type CommandState,
  type CommandIntent,
  type Notice,
  type Review,
} from "./types";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";
const CATALOGS = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };
export const SECTION_VALUES = [
  "available",
  "review",
  "library",
] as const satisfies readonly Target[];
export function useSkills(context: WorkbenchContext, locale: string) {
  const t = useTranslator(CATALOGS, locale);
  const {
    runtime,
    workspace: capturedWorkspace,
    signal: componentSignal,
    track,
  } = context;
  const workspace = capturedWorkspace;
  const [target, setTarget] = useState<Target>(
    workspace ? "available" : "library",
  );
  const focusSource = useRef({
    runtime,
    workspace,
    componentSignal,
    track,
    target,
  });
  useLayoutEffect(() => {
    focusSource.current = {
      runtime,
      workspace,
      componentSignal,
      track,
      target,
    };
  });
  const canRestoreFocus = () => {
    const current = focusSource.current;
    return (
      !componentSignal.aborted &&
      current.runtime === runtime &&
      current.workspace === workspace &&
      current.componentSignal === componentSignal &&
      current.track === track &&
      current.target === target
    );
  };
  const bodyViewport = useRef<HTMLDivElement>(null);
  const search = useSkillSearch(bodyViewport);
  const [read, setRead] = useState<Read>({ loading: true });
  const reading = useRef<AbortController>(undefined);
  const [opened, setOpened] = useState<OpenedDocument>();
  const documentReading = useRef<AbortController>(undefined);
  const catalogReturn = useRef<CatalogReturn>(undefined);
  const pendingFocus = useRef<{
    target: "document" | "catalog";
    active: Element | null;
  }>(null);
  const [command, setCommand] = useState<CommandState>();
  const [review, setReview] = useState<Review>();
  const reviewElement = useRef<HTMLElement>(null);
  function closeReview() {
    const form = reviewElement.current;
    if (form && canRestoreFocus())
      handoffFocus(
        form,
        review?.opener?.isConnected ? review.opener : search.field.current,
      );
    setReview(undefined);
  }
  const [notice, setNotice] = useState<Notice>();
  const [observationError, setObservationError] = useState<string>();
  const refresh = useCallback(async () => {
    reading.current?.abort();
    if (target !== "library" && !workspace) {
      setRead({ loading: false });
      return;
    }
    const controller = new AbortController();
    reading.current = controller;
    const signal = AbortSignal.any([componentSignal, controller.signal]);
    setRead((previous) => ({ ...previous, loading: true, error: undefined }));
    try {
      const workspaceId =
        target === "library" ? undefined : workspace!.workspaceId;
      let accepted: SkillSnapshot;
      switch (target) {
        case "library":
          accepted = {
            type: target,
            data: {
              items: await track(() =>
                runtime.skills.library({}, signal).autoPagingToArray(),
              ),
            },
          };
          break;
        case "available":
          accepted = {
            type: target,
            data: await track(async () => {
              const listing = runtime.skills.discover(
                { workspaceId: workspaceId! },
                signal,
              );
              const { diagnostics } = await listing;
              return {
                workspaceId: workspaceId!,
                items: await listing.autoPagingToArray(),
                diagnostics,
              };
            }),
          };
          break;
        case "review":
          accepted = {
            type: target,
            data: {
              items: await track(() =>
                runtime.skills
                  .proposals(
                    { workspaceId: workspaceId!, status: "open" },
                    signal,
                  )
                  .autoPagingToArray(),
              ),
            },
          };
          break;
      }
      if (!signal.aborted) setRead({ loading: false, accepted });
    } catch (error) {
      if (!signal.aborted)
        setRead((previous) => ({
          ...previous,
          loading: false,
          error: {
            kind:
              isErrorType(error, "capability_unavailable") &&
              error.data.ref?.type === "feature" &&
              error.data.ref.id === "skills"
                ? "unavailable"
                : "failed",
            detail: failure(error),
          },
        }));
    }
  }, [runtime, componentSignal, track, workspace, target]);
  const readDocument = useCallback(
    async ({
      skill,
      workspaceId,
    }: Pick<OpenedDocument, "skill" | "workspaceId">) => {
      documentReading.current?.abort();
      const controller = new AbortController();
      documentReading.current = controller;
      const signal = AbortSignal.any([componentSignal, controller.signal]);
      setOpened(
        (previous) =>
          previous && { ...previous, loading: true, error: undefined },
      );
      try {
        const accepted = await track(() =>
          runtime.skills.get(
            { skillId: skill.id, version: skill.version, workspaceId },
            signal,
          ),
        );
        if (!signal.aborted)
          setOpened(
            (previous) => previous && { ...previous, loading: false, accepted },
          );
      } catch (error) {
        if (!signal.aborted)
          setOpened(
            (previous) =>
              previous && {
                ...previous,
                loading: false,
                error: failure(error),
              },
          );
      }
    },
    [componentSignal, track, runtime],
  );
  useEffect(() => () => documentReading.current?.abort(), []);
  const refreshOwners = useEffectEvent(() => {
    void refresh();
    if (opened) void readDocument(opened);
  });
  useEffect(() => {
    setObservationError(undefined);
    const stop = observeRuntimeSnapshot(
      { runtime, signal: componentSignal, track },
      {
        topics: [
          {
            name: "skills",
            ...(workspace?.workspaceId
              ? { workspaceId: workspace.workspaceId }
              : {}),
          },
        ],
      },
      refreshOwners,
      (error) => setObservationError(failure(error)),
    );
    return () => {
      stop();
      reading.current?.abort();
    };
  }, [runtime, componentSignal, track, workspace, refresh]);
  function navigate(next: Target) {
    if (command || componentSignal.aborted) return;
    if (next === target) {
      void refresh();
      return;
    }
    reading.current?.abort();
    setRead({ loading: true });
    setTarget(next);
    setReview(undefined);
    setNotice(undefined);
    search.reset();
  }
  function openDocument(skill: SkillRecord, opener: HTMLElement) {
    if (snapshot?.type !== "available") return;
    const workspaceId = snapshot.data.workspaceId;
    if (command || componentSignal.aborted) return;
    catalogReturn.current = {
      opener,
      scrollTop: bodyViewport.current?.scrollTop ?? 0,
    };
    pendingFocus.current = {
      target: "document",
      active: opener.ownerDocument.activeElement,
    };
    setOpened({ skill, workspaceId, loading: true });
    setReview(undefined);
    setNotice(undefined);
    void readDocument({ skill, workspaceId });
  }
  function closeDocument() {
    documentReading.current?.abort();
    pendingFocus.current = {
      target: "catalog",
      active: bodyViewport.current?.ownerDocument.activeElement ?? null,
    };
    setOpened(undefined);
  }
  useLayoutEffect(() => {
    const requested = pendingFocus.current;
    pendingFocus.current = null;
    if (!requested) return;
    const viewport = bodyViewport.current;
    const active = viewport?.ownerDocument.activeElement;
    const focusIsUnclaimed =
      active === requested.active || active === active?.ownerDocument.body;
    if (requested.target === "document") {
      if (viewport) {
        viewport.scrollTop = 0;
        if (focusIsUnclaimed) viewport.focus({ preventScroll: true });
      }
    } else {
      const catalog = catalogReturn.current;
      if (viewport && catalog) viewport.scrollTop = catalog.scrollTop;
      const opener = catalog?.opener;
      if (focusIsUnclaimed)
        (opener?.isConnected ? opener : search.field.current)?.focus();
    }
  }, [opened]);
  async function observe(captured: Command) {
    try {
      const result = await captured.promise;
      if (!componentSignal.aborted) {
        setCommand(undefined);
        if (
          "decision" in result &&
          result.decision === "approved" &&
          result.state !== "published"
        ) {
          setNotice({
            kind: "failure",
            intent: captured.intent,
            detail: t("notice.unpublished", {
              detail: result.problem?.message ?? result.state,
            }),
          });
        } else setNotice({ kind: "completed", intent: captured.intent });
        if (captured.opener && canRestoreFocus())
          handoffFocus(captured.opener, search.field.current);
        void refresh();
      }
    } catch (error) {
      if (componentSignal.aborted) return;
      if (mutationSettlementIsUnknown(error)) {
        setCommand({
          phase: "uncertain",
          command: captured,
          error: failure(error),
        });
      } else {
        setCommand(undefined);
        setNotice(
          isErrorType(error, "proposal_changed") ||
            isErrorType(error, "source_changed")
            ? { kind: "revisionConflict", intent: captured.intent }
            : {
                kind: "failure",
                intent: captured.intent,
                detail: failure(error),
              },
        );
        void refresh();
      }
    }
  }
  function submit(
    make: () => MutationPromise<ManagedSkill | Publication>,
    intent: CommandIntent,
    opener?: HTMLElement,
  ) {
    if (command || componentSignal.aborted) return;
    try {
      const captured = { promise: track(make), intent, opener };
      closeReview();
      setCommand({ phase: "submitting", command: captured });
      setNotice(undefined);
      void observe(captured);
    } catch (error) {
      if (!componentSignal.aborted)
        setNotice({ kind: "failure", intent, detail: failure(error) });
    }
  }
  function toggleArchived(skill: ManagedSkill) {
    const restore = skill.state === "archived";
    submit(
      () =>
        runtime.skills.setState({
          skillId: skill.id,
          version: skill.version,
          state: restore ? "active" : "archived",
        }),
      { action: restore ? "restore" : "archive", name: skill.name },
    );
  }
  function beginReview(
    proposal: SkillProposal,
    decision: Review["decision"],
    opener: HTMLElement,
  ) {
    setReview({ proposal: structuredClone(proposal), decision, opener });
  }
  function confirmReview() {
    if (!review || !workspace) return;
    const {
      id: proposalId,
      version,
      digest,
      author,
      name,
      workspaceId,
    } = review.proposal;
    submit(
      () =>
        runtime.skills.review({
          proposalId,
          version,
          digest,
          author,
          workspaceId,
          decision: review.decision,
        }),
      { action: review.decision, name },
      review.opener,
    );
  }
  function reconcile() {
    if (command?.phase !== "uncertain" || componentSignal.aborted) return;
    const original = command.command;
    try {
      const retry = {
        ...original,
        promise: track(() =>
          original.promise.retry({ signal: componentSignal }),
        ),
      };
      setCommand({ phase: "submitting", command: retry });
      void observe(retry);
    } catch (error) {
      if (!componentSignal.aborted)
        setCommand({
          phase: "uncertain",
          command: original,
          error: failure(error),
        });
    }
  }
  const snapshot = read.accepted;
  const rows: SkillRecord[] = snapshot?.data.items ?? [];
  const matching = search.matching(rows);
  const disabled = Boolean(command) || read.loading || Boolean(read.error);
  const title = t(`section.${target}`);
  const skillDocument = opened?.accepted;
  return {
    canRestoreFocus,
    t,
    bodyViewport,
    opened,
    review,
    beginReview,
    closeReview,
    confirmReview,
    reviewElement,
    closeDocument,
    target,
    readDocument,
    skillDocument,
    command,
    navigate,
    search,
    read,
    refresh,
    title,
    snapshot,
    observationError,
    notice,
    reconcile,
    workspace,
    disabled,
    toggleArchived,
    rows,
    matching,
    openDocument,
  };
}

export type SkillsState = ReturnType<typeof useSkills>;
