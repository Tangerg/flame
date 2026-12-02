import { iconGlyph } from "@/ui/icons/index";
import * as stylex from "@stylexjs/stylex";
import { type BlockStatus, type QuestionItem } from "@/features/agent/public/contentBlock";
import { useId, useLayoutEffect, useRef, useState, type ChangeEvent } from "react";
import { ChoiceList, ChoiceOption } from "@/ui/index";
import { Icon } from "@/ui/index";
import { Surface } from "@/ui/index";
import { Badge, Button, IconButton, isConcealed, TextArea, TextField } from "@flame/ui";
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
import { vocab } from "@flame/ui";
const qc = stylex.create({
  request: {
    display: "flex",
    minHeight: 0,
    maxHeight: "var(--composer-surface-limit, none)",
    flexDirection: "column",
  },
  reading: { minHeight: 0, overflowY: "auto", overscrollBehavior: "contain" },
  askBody: { paddingTop: space.s1, paddingBottom: space.s0_5 },
  settledLine: { display: "block", minWidth: 0 },
  settledList: { display: "flex", flexDirection: "column", gap: space.s3 },
  settledItem: { display: "flex", flexDirection: "column", gap: space.s1 },
  settledAsk: {
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    lineHeight: leading.body,
    color: color.fgMuted,
  },
  settledAnswer: {
    whiteSpace: "pre-wrap",
    overflowWrap: "break-word",
    lineHeight: leading.body,
    color: color.fgFaint,
  },
  pager: {
    display: "flex",
    flexShrink: 0,
    alignItems: "center",
    gap: space.s1,
    color: color.fgFaint,
  },
  pageCount: { minWidth: space.s10, textAlign: "center", fontVariantNumeric: "tabular-nums" },
  choices: {
    display: "flex",
    flexDirection: "column",
    gap: space.s1,
    // The card's content inset; ChoiceList bleeds its row fills back out by s2.
    paddingInline: space.s4,
    paddingTop: space.s1,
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
    color: color.fg,
  },
  optionDescription: { flexBasis: "100%", minWidth: 0, overflowWrap: "anywhere" },
  field: { paddingInline: space.s2, paddingBlock: space.s1_5 },
  textArea: { maxHeight: "calc(var(--spacing) * 40)" },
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
  freeMarkOn: { borderColor: color.fg, backgroundColor: color.fg, color: surface.canvas },
  freeMarkOff: {
    borderColor: surface.field,
    backgroundColor: surface.surface2,
    color: color.fgMuted,
  },
  freeField: { height: space.s5, padding: 0, lineHeight: leading.body },
  footerShrink: { flexShrink: 0 },
});

interface Props {
  sessionId: string;
  status: BlockStatus;
  resumeRunId?: string;
  itemId?: string;
  questions: QuestionItem[];
  answered?: boolean;
  answers?: string[][];
  opened?: boolean;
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

export function QuestionCard({
  sessionId,
  status,
  resumeRunId,
  itemId,
  questions,
  answered,
  answers,
  opened,
}: Props) {
  const t = useT();
  const questionCardId = useId();
  const runtimeAvailable = useRuntimeCommandsAvailable();
  const [draft, setDraft] = useState<QuestionDraft>(() => createQuestionDraft(questions));
  const [questionIndex, setQuestionIndex] = useState(0);
  const [settledOpen, setSettledOpen] = useState(false);
  const requestRef = useRef<HTMLDivElement>(null);
  const questionFocusIntent = useRef<{ origin: Element | null } | null>(null);
  const previouslyOpened = useRef(false);
  const activeQuestionRef = useRef<HTMLDivElement>(null);
  const actions = useQuestionCardActions({ sessionId, resumeRunId, itemId, questions, draft });
  const activeIndex = Math.min(questionIndex, Math.max(questions.length - 1, 0));
  const activeQuestion = questions[activeIndex];
  const activeDraft = draft[activeIndex] ?? { selected: [], text: "" };
  const activeQuestionComplete = activeQuestion
    ? questionDraftComplete([activeQuestion], [activeDraft])
    : false;
  const explicitFreeform = activeDraft.text.trim().length > 0;
  const isLastQuestion = activeIndex >= questions.length - 1;

  useLayoutEffect(() => {
    const opening = opened === true && !previouslyOpened.current;
    previouslyOpened.current = opened === true;
    const intent = questionFocusIntent.current;
    questionFocusIntent.current = null;
    if (!opening && !intent) return;
    const request = requestRef.current;
    const question = activeQuestionRef.current;
    if (!request || !question) return;
    const doc = request.ownerDocument;
    const origin = intent ? intent.origin : doc.activeElement;
    const canceledState = { value: false };
    // Let composite items publish their roving indexes before moving page focus.
    queueMicrotask(() => {
      const active = doc.activeElement;
      const ownsFocus =
        active === origin || (!origin?.isConnected && active === doc.body);
      if (canceledState.value || !question.isConnected || isConcealed(question) || !ownsFocus)
        return;
      const target =
        question.querySelector<HTMLElement>('[aria-checked="true"]:not(:disabled)') ??
        question.querySelector<HTMLElement>(
          ':is([role="radio"], [role="checkbox"], textarea, input:not([type="hidden"])):not(:disabled)',
        ) ??
        request;
      target.focus();
    });
    return () => {
      canceledState.value = true;
    };
  }, [activeIndex, opened]);

  const navigateQuestion = (nextIndex: number) => {
    const bounded = Math.min(Math.max(nextIndex, 0), Math.max(questions.length - 1, 0));
    if (bounded === activeIndex) return;
    questionFocusIntent.current = { origin: document.activeElement };
    setQuestionIndex(bounded);
  };

  const settled = questionCardSettledView({
    status,
    resumeRunId,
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
      variant="prompt"
      inset="none"
      tabIndex={-1}
      role="group"
      aria-labelledby={promptId}
      data-slot="question-request-surface"
      data-chrome-focus
      className={stylex.props(ms.cardClip, qc.request).className}
    >
      <div {...stylex.props(qc.reading)}>
        <div {...stylex.props(ms.cardHeadTight)}>
          <h3 id={promptId} className={stylex.props(ms.cardPromptFlush, typeStep.uiMd).className}>
            {activeQuestion.prompt}
          </h3>
          {questions.length > 1 && (
            <div {...stylex.props(qc.pager, typeStep.uiXs)}>
              <IconButton
                icon={iconGlyph("chevron-left")}
                size="xs"
                quiet
                disabled={activeIndex === 0}
                focusableWhenDisabled
                aria-label={t("question.action.previous")}
                onClick={() => navigateQuestion(activeIndex - 1)}
              />
              <span {...stylex.props(qc.pageCount)}>
                {t("question.progress", { current: activeIndex + 1, total: questions.length })}
              </span>
              <IconButton
                icon={iconGlyph("chevron-right")}
                size="xs"
                quiet
                disabled={isLastQuestion}
                focusableWhenDisabled
                aria-label={t("question.action.next")}
                onClick={() => navigateQuestion(activeIndex + 1)}
              />
            </div>
          )}
        </div>

        <div ref={activeQuestionRef} {...stylex.props(qc.choices)}>
          {activeQuestion.type === "choice" && (
            <ChoiceList
              multiple={activeQuestion.multiple}
              value={activeDraft.selected}
              values={activeQuestion.options.map((option) => option.label)}
              labelledBy={promptId}
              disabled={!runtimeAvailable}
              numbered
              pending={actions.disabled}
              onValueChange={(selected) => selectOptions(activeQuestion, selected)}
            >
              {activeQuestion.options.map((option, optionIndex) => {
                const selected = activeDraft.selected.includes(option.label);
                const recommended = option.label.endsWith(RECOMMENDED_SUFFIX);
                const label = recommended
                  ? option.label.slice(0, -RECOMMENDED_SUFFIX.length)
                  : option.label;
                return (
                  <ChoiceOption
                    key={option.label}
                    multiple={activeQuestion.multiple}
                    value={option.label}
                    selected={selected}
                    ordinal={optionIndex + 1}
                    label={option.label}
                    description={option.description}
                    disabled={!runtimeAvailable}
                    pending={actions.disabled}
                  >
                    <span {...stylex.props(qc.optionLine)}>
                      <span {...stylex.props(qc.optionLabel, typeStep.uiMd)}>{label}</span>
                      {recommended && <Badge>{t("question.recommended")}</Badge>}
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

          {activeQuestion.type === "text" && (
            <div {...stylex.props(qc.field)}>
              <TextArea
                size="sm"
                rows={4}
                value={activeDraft.text}
                aria-label={activeQuestion.prompt}
                placeholder={t("question.freetext.placeholder")}
                disabled={!runtimeAvailable}
                pending={actions.disabled}
                onChange={handleAnswerChange}
                className={stylex.props(qc.textArea).className}
              />
            </div>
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
              <TextField
                variant="bare"
                value={activeDraft.text}
                aria-label={activeQuestion.prompt}
                placeholder={t("question.freetext.placeholder")}
                disabled={!runtimeAvailable}
                pending={actions.disabled}
                onChange={handleAnswerChange}
                styles={qc.freeField}
              />
            </div>
          )}
        </div>
      </div>
      <div {...stylex.props(ms.cardActions, qc.footerShrink)}>
        <Button variant="outline" size="sm" disabled={actionsBlocked} onClick={skipCurrent}>
          {t(isLastQuestion ? "question.action.skipSubmit" : "question.action.skip")}
        </Button>
        <Button
          variant="primary"
          size="sm"
          disabled={actionsBlocked || !activeQuestionComplete}
          onClick={confirmCurrent}
        >
          {t(isLastQuestion ? "question.action.submit" : "question.action.advance")}
        </Button>
      </div>
    </Surface>
  );
}
