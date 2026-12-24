import type { Request } from "@flame/runtime-client/wire";
import * as stylex from "@stylexjs/stylex";
import { type BlockStatus, type QuestionItem } from "@/features/agent/public/contentBlock";
import { useId, useLayoutEffect, useRef, useState, type ChangeEvent, type Ref } from "react";
import {
  Button,
  ButtonPrimitive,
  ChoiceList,
  ChoiceOption,
  Chip,
  Input,
  isConcealed,
  Spinner,
  TextArea,
  Tooltip,
  vocab,
} from "@flame/ui";
import { Icon, Surface } from "@/ui/index";
import { AgentActivityDisclosure } from "@/ui/agent/index";
import { useT } from "@/lib/i18n/index";
import {
  clearQuestionAnswer,
  createQuestionDraft,
  questionAnswerText,
  questionDraftComplete,
  setQuestionOptions,
  setQuestionText,
  type QuestionAnswers,
  type QuestionDraft,
} from "@/features/agent/public/messagePresentation";
import {
  questionCardSettledView,
  useQuestionCardActions,
} from "@/features/chat/message/application/questionCardModel";
import { useRuntimeCommandsAvailable } from "@/features/connection/public/serviceStatus";
import {
  color,
  corner,
  edge,
  leading,
  motion,
  radius,
  space,
  surface,
  type as typeStep,
  weight,
} from "@flame/ui/tokens.stylex";
import { chatStyles as ct } from "@/ui/agent/chatStyles";
import { messageStyles as ms } from "@/features/chat/message/ui/messageStyles";

const qc = stylex.create({
  request: {
    display: "flex",
    minHeight: 0,
    flexDirection: "column",
  },
  reading: { minHeight: 0, overflowY: "auto", overscrollBehavior: "contain" },
  head: {
    flexShrink: 0,
    maxHeight: "min(12rem, 22cqh)",
    overflowY: "auto",
    overscrollBehavior: "contain",
  },
  prompt: {
    display: "block",
    paddingInline: space.s4,
    paddingTop: space.s3,
    paddingBottom: space.s2,
  },
  toggle: {
    display: "flex",
    alignItems: "center",
    minHeight: "max(var(--control-target-min), var(--control-height-lg))",
    borderRadius: radius.card,
    width: "100%",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: space.s2_5,
    textAlign: "start",
    cursor: "var(--cursor-interactive)",
    backgroundColor: { "@media (hover: hover)": { ":hover": surface.hover } },
    transitionProperty: "background-color",
    transitionDuration: motion.color,
  },
  caret: {
    flexShrink: 0,
    color: color.muted,
    transitionProperty: "rotate",
    transitionDuration: motion.med,
    transitionTimingFunction: motion.easeOut,
  },
  foldedCaret: { rotate: "180deg" },
  panel: {
    display: "grid",
    minHeight: 0,
    gridTemplateRows: "1fr",
    opacity: 1,
    transitionProperty: "grid-template-rows, opacity",
    transitionTimingFunction: motion.easeOut,
    transitionDuration: motion.med,
  },
  collapsed: { gridTemplateRows: "0fr", opacity: 0, transitionDuration: motion.fast },
  content: { minHeight: 0, display: "flex", flexDirection: "column", overflow: "clip" },
  askBody: { paddingTop: space.s1, paddingBottom: space.s0_5 },
  settledLine: { display: "block", minWidth: 0 },
  settledList: { display: "flex", flexDirection: "column", gap: space.s3 },
  settledItem: { display: "flex", flexDirection: "column", gap: space.s1 },
  settledAsk: {
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
    color: color.muted,
  },
  settledAnswer: {
    whiteSpace: "pre-wrap",
    overflowWrap: "break-word",
    lineHeight: leading.body,
    color: color.foregroundFaint,
  },
  pager: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1,
    marginInlineEnd: "auto",
    color: color.muted,
  },
  pageCount: { minWidth: space.s10, textAlign: "center", fontVariantNumeric: "tabular-nums" },
  choices: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
    // The card's content inset; ChoiceList bleeds its row fills back out by s2.
    paddingInline: space.s4,
    paddingTop: { default: space.s1, "@container (max-height: 30rem)": 0 },
    paddingBottom: 0,
  },
  optionLine: {
    display: "flex",
    flexWrap: "wrap",
    minWidth: 0,
    flex: 1,
    alignItems: "baseline",
    columnGap: space.s2,
    rowGap: space.s0_5,
  },
  optionLabel: {
    minWidth: 0,
    maxWidth: "100%",
    overflowWrap: "anywhere",
    fontWeight: weight.medium,
    color: color.foreground,
  },
  optionDescription: { flexBasis: "100%", minWidth: 0, overflowWrap: "anywhere" },
  field: {
    paddingBlockStart: { default: space.s1_5, "@container (max-height: 30rem)": 0 },
    paddingBlockEnd: space.s1_5,
  },
  textArea: {
    minHeight: "calc(3lh + 1rem)",
    maxHeight: "min(8lh, 32dvh)",
    display: "block",
    resize: "none",
  },
  // Shares ChoiceList's row geometry, so the mark sits on the choice marks and the text on
  // their labels.
  freeRow: {
    display: "flex",
    marginInline: `calc(-1 * ${space.s2})`,
    minHeight: space.s8,
    borderRadius: radius.field,
    alignItems: "center",
    gap: space.s2,
    backgroundColor: { default: null, ":focus-within": surface.hover },
    paddingInline: space.s2,
    paddingBlock: space.s1_5,
    transitionProperty: "background-color",
    transitionDuration: motion.color,
    transitionTimingFunction: motion.easeState,
  },
  freeMark: {
    display: "grid",
    height: "var(--control-mark-size)",
    width: "var(--control-mark-size)",
    flexShrink: 0,
    placeItems: "center",
    borderWidth: edge.control,
    borderStyle: "solid",
  },
  freeMarkOn: {
    borderColor: color.foreground,
    backgroundColor: color.foreground,
    color: surface.canvas,
  },
  freeMarkOff: {
    borderColor: surface.border,
    backgroundColor: surface.default,
    color: color.muted,
  },
  freeField: { minWidth: 0, flex: 1, paddingBlock: space.s1_5, lineHeight: leading.body },
  footer: {
    flexShrink: 0,
    paddingInline: { default: space.s4, "@container (max-height: 30rem)": space.s3 },
    paddingBottom: { default: space.s4, "@container (max-height: 30rem)": space.s3 },
  },
  actions: { display: "flex", alignItems: "center", maxWidth: "100%", gap: space.s2 },
  action: { minWidth: 0, flexShrink: 1, textAlign: "center" },
  unanswered: { marginInlineEnd: "auto" },
});

interface Props {
  request?: Request;
  status: BlockStatus;
  questions: QuestionItem[];
  answered?: boolean;
  answers?: string[][];
  disclosure?: {
    opening: { origin: Element | null } | null;
    toggle: Ref<HTMLButtonElement>;
    onToggle(): void;
  };
}

const RECOMMENDED_SUFFIX = " (Recommended)";

// A settled question shows what was asked, with its answers or that it was dismissed.
function SettledQuestions({
  questions,
  answers,
  open,
  onOpenChange,
}: {
  questions: Props["questions"];
  answers: QuestionAnswers | undefined;
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const t = useT();
  return (
    <AgentActivityDisclosure
      icon="question"
      shell="line"
      open={open}
      onOpenChange={onOpenChange}
      label={
        <span {...stylex.props(qc.settledLine, vocab.truncate, vocab.muted)}>
          {answers
            ? t("question.settled.question", { count: questions.length })
            : t("question.settled.dismissed")}
        </span>
      }
      contentClassName={stylex.props(qc.askBody).className}
    >
      <div {...stylex.props(qc.settledList)}>
        {questions.map((question, index) => (
          <div key={index} {...stylex.props(qc.settledItem)}>
            <div {...stylex.props(qc.settledAsk, typeStep.uiSm)}>{question.prompt}</div>
            {answers && (
              <div data-settled-answer="" {...stylex.props(qc.settledAnswer, typeStep.uiSm)}>
                {questionAnswerText(answers, index) || t("question.settled.noAnswer")}
              </div>
            )}
          </div>
        ))}
      </div>
    </AgentActivityDisclosure>
  );
}

export function QuestionCard({ request, status, questions, answered, answers, disclosure }: Props) {
  const opening = disclosure?.opening;
  const expanded = !disclosure || opening !== null;
  const t = useT();
  const questionCardId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const [draft, setDraft] = useState<QuestionDraft>(() => createQuestionDraft(questions));
  const [questionIndex, setQuestionIndex] = useState(0);
  const [settledOpen, setSettledOpen] = useState(false);
  const requestRef = useRef<HTMLDivElement>(null);
  const readingRef = useRef<HTMLDivElement>(null);
  const questionFocusIntent = useRef<{ origin: Element | null } | null>(null);
  const previousOpening = useRef<typeof opening>(null);
  const activeQuestionRef = useRef<HTMLDivElement>(null);
  const actions = useQuestionCardActions({ request, questions, draft });
  const activeIndex = Math.min(questionIndex, Math.max(questions.length - 1, 0));
  const activeQuestion = questions[activeIndex];
  const activeDraft = draft[activeIndex] ?? { selected: [], text: "" };
  const activeQuestionComplete = activeQuestion
    ? questionDraftComplete([activeQuestion], [activeDraft])
    : false;
  const explicitFreeform = activeDraft.text.trim().length > 0;
  const isLastQuestion = activeIndex >= questions.length - 1;
  const unansweredElsewhere = isLastQuestion
    ? questions.filter(
        (question, index) =>
          index !== activeIndex &&
          !questionDraftComplete([question], [draft[index] ?? { selected: [], text: "" }]),
      ).length
    : 0;
  const unansweredId = `${questionCardId}-unanswered`;

  useLayoutEffect(() => {
    const intent =
      questionFocusIntent.current ?? (opening !== previousOpening.current ? opening : null);
    previousOpening.current = opening;
    questionFocusIntent.current = null;
    if (!intent) return;
    const request = requestRef.current;
    const reading = readingRef.current;
    const question = activeQuestionRef.current;
    if (!request || !reading || !question) return;
    const doc = request.ownerDocument;
    const { origin } = intent;
    let canceled = false;
    // Let composite items publish their roving indexes before moving page focus.
    queueMicrotask(() => {
      const active = doc.activeElement;
      const ownsFocus = active === origin || (!origin?.isConnected && active === doc.body);
      if (canceled || !question.isConnected || isConcealed(question) || !ownsFocus) return;
      reading.scrollTop = 0;
      const target =
        question.querySelector<HTMLElement>('[aria-checked="true"]:not(:disabled)') ??
        question.querySelector<HTMLElement>(
          ':is([role="radio"], [role="checkbox"], textarea, input:not([type="hidden"])):not(:disabled)',
        );
      (target ?? request).focus();
    });
    return () => {
      canceled = true;
    };
  }, [activeIndex, opening]);

  const navigateQuestion = (nextIndex: number) => {
    const bounded = Math.min(Math.max(nextIndex, 0), Math.max(questions.length - 1, 0));
    if (bounded === activeIndex) return;
    questionFocusIntent.current = {
      origin: requestRef.current?.ownerDocument.activeElement ?? null,
    };
    setQuestionIndex(bounded);
  };

  const settled = questionCardSettledView({
    status,
    resumeRunId: request?.rootRunId,
    answered,
    pending: actions.pending,
    answers,
  });

  if (settled.settled)
    return (
      <SettledQuestions
        questions={questions}
        answers={settled.answers}
        open={settledOpen}
        onOpenChange={setSettledOpen}
      />
    );

  const actionsBlocked = actions.disabled || !runtimeAvailable;

  const submitOrAdvance = (nextDraft: QuestionDraft) => {
    setDraft(nextDraft);
    if (isLastQuestion) actions.submit(nextDraft);
    else navigateQuestion(activeIndex + 1);
  };

  const selectOptions = (
    question: Extract<QuestionItem, { type: "choice" }>,
    selected: string[],
  ) => {
    if (actionsBlocked) return;
    setDraft((previous) => setQuestionOptions(previous, activeIndex, question, selected));
  };

  const skipCurrent = () => {
    if (actionsBlocked) return;
    submitOrAdvance(clearQuestionAnswer(draft, activeIndex));
  };

  const confirmCurrent = () => {
    if (actionsBlocked || !activeQuestionComplete) return;
    submitOrAdvance(draft);
  };

  const handleAnswerChange = (event: ChangeEvent<HTMLTextAreaElement | HTMLInputElement>) => {
    if (!activeQuestion) return;
    const value = event.currentTarget.value;
    if (actionsBlocked) return;
    setDraft((previous) => setQuestionText(previous, activeIndex, activeQuestion, value));
  };

  if (!activeQuestion) return null;

  const promptId = `${questionCardId}-prompt-${activeIndex}`;

  return (
    <Surface
      ref={requestRef}
      inset="none"
      tabIndex={-1}
      role="group"
      aria-labelledby={promptId}
      data-slot="question-request-surface"
      data-chrome-focus
      className={stylex.props(ms.cardClip, qc.request).className}
    >
      <h3 aria-labelledby={promptId} {...stylex.props(qc.head, ms.cardPromptFlush, typeStep.uiMd)}>
        {disclosure ? (
          <ButtonPrimitive
            ref={disclosure.toggle}
            aria-label={t(expanded ? "question.action.close" : "question.action.open")}
            aria-describedby={promptId}
            aria-expanded={expanded}
            aria-controls={questionCardId}
            data-focus-inset=""
            onClick={disclosure.onToggle}
            {...stylex.props(qc.toggle)}
          >
            <Icon name="question" size="md" {...stylex.props(vocab.hold, vocab.accent)} />
            <span id={promptId} {...stylex.props(vocab.fill, !expanded && vocab.truncate)}>
              {activeQuestion.prompt}
            </span>
            <Icon
              name="chevron-down"
              size="sm"
              {...stylex.props(qc.caret, !expanded && qc.foldedCaret)}
            />
          </ButtonPrimitive>
        ) : (
          <span id={promptId} {...stylex.props(qc.prompt)}>
            {activeQuestion.prompt}
          </span>
        )}
      </h3>
      <div
        id={questionCardId}
        inert={!expanded}
        {...stylex.props(qc.panel, !expanded && qc.collapsed)}
      >
        <div {...stylex.props(qc.content)}>
          <div ref={readingRef} {...stylex.props(qc.reading)}>
            <div ref={activeQuestionRef} {...stylex.props(qc.choices)}>
              {activeQuestion.type === "choice" && (
                <ChoiceList
                  multiple={activeQuestion.multiple}
                  value={activeDraft.selected}
                  values={activeQuestion.options.map((option) => option.id)}
                  aria-labelledby={promptId}
                  disabled={!runtimeAvailable}
                  numbered
                  pending={actions.disabled}
                  onValueChange={(selected) => selectOptions(activeQuestion, selected)}
                >
                  {activeQuestion.options.map((option, optionIndex) => {
                    const selected = activeDraft.selected.includes(option.id);
                    const recommended = option.label.endsWith(RECOMMENDED_SUFFIX);
                    const label = activeQuestion.planReview
                      ? t(
                          option.id === "approvePlan"
                            ? "plan.review.approve"
                            : option.id === "requestChanges"
                              ? "plan.review.revise"
                              : "plan.review.reject",
                        )
                      : activeQuestion.field?.kind === "boolean"
                        ? t(
                            option.id === "true"
                              ? "question.boolean.true"
                              : "question.boolean.false",
                          )
                        : recommended
                          ? option.label.slice(0, -RECOMMENDED_SUFFIX.length)
                          : option.label;
                    return (
                      <ChoiceOption
                        key={option.id}
                        multiple={activeQuestion.multiple}
                        value={option.id}
                        selected={selected}
                        ordinal={optionIndex + 1}
                        label={label}
                        description={option.description}
                        disabled={!runtimeAvailable}
                        pending={actions.disabled}
                      >
                        <span {...stylex.props(qc.optionLine)}>
                          <span {...stylex.props(qc.optionLabel, typeStep.uiMd)}>{label}</span>
                          {recommended && <Chip>{t("question.recommended")}</Chip>}
                          {option.description && (
                            <span
                              className={
                                stylex.props(
                                  qc.optionDescription,
                                  ct.bodyLeading,
                                  vocab.muted,
                                  typeStep.uiSm,
                                ).className
                              }
                            >
                              {option.description}
                            </span>
                          )}
                        </span>
                      </ChoiceOption>
                    );
                  })}
                </ChoiceList>
              )}

              {activeQuestion.type === "text" && !activeQuestion.field?.sensitive && (
                <div {...stylex.props(qc.field)}>
                  <TextArea
                    fullWidth
                    rows={3}
                    value={activeDraft.text}
                    aria-label={activeQuestion.prompt}
                    placeholder={t("question.freetext.placeholder")}
                    disabled={!runtimeAvailable}
                    onChange={handleAnswerChange}
                    readOnly={actions.disabled}
                    aria-disabled={actions.disabled || undefined}
                    {...stylex.props(vocab.autosize, qc.textArea)}
                  />
                </div>
              )}

              {activeQuestion.type === "text" && activeQuestion.field?.sensitive && (
                <Input
                  type="password"
                  autoComplete="off"
                  aria-label={activeQuestion.prompt}
                  value={activeDraft.text}
                  disabled={actionsBlocked}
                  onChange={handleAnswerChange}
                />
              )}
              {activeQuestion.type === "choice" &&
                activeQuestion.planReview &&
                activeDraft.selected[0] === "requestChanges" && (
                  <TextArea
                    rows={3}
                    value={activeDraft.text}
                    aria-label={t("plan.review.changes")}
                    placeholder={t("plan.review.changes")}
                    onChange={handleAnswerChange}
                    disabled={actionsBlocked}
                  />
                )}
              {activeQuestion.type === "choice" && activeQuestion.allowCustom && (
                <div {...stylex.props(qc.freeRow)}>
                  <span
                    aria-hidden
                    {...stylex.props(
                      qc.freeMark,
                      corner.pill,
                      explicitFreeform ? qc.freeMarkOn : qc.freeMarkOff,
                    )}
                  >
                    <Icon name="edit" size="xs" />
                  </span>
                  <Input
                    type={activeQuestion.field?.sensitive ? "password" : "text"}
                    autoComplete="off"
                    value={activeDraft.text}
                    aria-label={activeQuestion.prompt}
                    placeholder={t("question.freetext.placeholder")}
                    disabled={!runtimeAvailable}
                    onChange={handleAnswerChange}
                    readOnly={actions.disabled}
                    aria-disabled={actions.disabled || undefined}
                    {...stylex.props(qc.freeField)}
                  />
                </div>
              )}
            </div>
          </div>
          <div {...stylex.props(ms.cardActions, qc.footer)}>
            {questions.length > 1 && (
              <div {...stylex.props(qc.pager, typeStep.uiSm)}>
                <Tooltip>
                  <Button
                    disabled={activeIndex === 0 || actions.pending}
                    focusableWhenDisabled
                    aria-label={t("question.action.previous")}
                    onClick={() => navigateQuestion(activeIndex - 1)}
                    variant="ghost"
                    isIconOnly
                    size="sm"
                  >
                    <Icon name="chevron-left" size="xs" />
                  </Button>
                  <Tooltip.Content>{t("question.action.previous")}</Tooltip.Content>
                </Tooltip>
                <span {...stylex.props(qc.pageCount)}>
                  {t("question.progress", { current: activeIndex + 1, total: questions.length })}
                </span>
                <Tooltip>
                  <Button
                    disabled={isLastQuestion || actions.pending}
                    focusableWhenDisabled
                    aria-label={t("question.action.next")}
                    onClick={() => navigateQuestion(activeIndex + 1)}
                    variant="ghost"
                    isIconOnly
                    size="sm"
                  >
                    <Icon name="chevron-right" size="xs" />
                  </Button>
                  <Tooltip.Content>{t("question.action.next")}</Tooltip.Content>
                </Tooltip>
              </div>
            )}
            {unansweredElsewhere > 0 && (
              <span id={unansweredId} {...stylex.props(qc.unanswered, vocab.muted, typeStep.uiSm)}>
                {t("question.unanswered", { count: unansweredElsewhere })}
              </span>
            )}
            <div {...stylex.props(qc.actions)}>
              {actions.pending && <Spinner size="sm" aria-label={t("common.loading")} />}
              {actions.canDecline && (
                <Button
                  disabled={actionsBlocked}
                  onClick={actions.decline}
                  variant="ghost"
                  size="sm"
                  {...stylex.props(qc.action)}
                >
                  {t("question.action.decline")}
                </Button>
              )}
              {activeQuestion.field?.required === false && (
                <Button
                  disabled={actionsBlocked || (isLastQuestion && unansweredElsewhere > 0)}
                  onClick={skipCurrent}
                  variant="ghost"
                  size="sm"
                  {...stylex.props(qc.action)}
                >
                  {t(isLastQuestion ? "question.action.skipSubmit" : "question.action.skip")}
                </Button>
              )}
              <Button
                disabled={
                  actionsBlocked || !activeQuestionComplete || (isLastQuestion && !actions.complete)
                }
                aria-describedby={unansweredElsewhere > 0 ? unansweredId : undefined}
                onClick={confirmCurrent}
                variant="primary"
                size="sm"
                {...stylex.props(qc.action)}
              >
                {t(isLastQuestion ? "question.action.submit" : "question.action.advance")}
              </Button>
            </div>
          </div>
        </div>
      </div>
    </Surface>
  );
}
