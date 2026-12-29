import {
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type SyntheticEvent,
} from "react";
import { effect, type ComponentContext } from "@a2ui/web_core";
import type { Translate } from "@flame/component-sdk";
import {
  bequeathFocus,
  Button,
  Checkbox,
  ChoiceField,
  Flow,
  FormField,
  Input,
  isImeKey,
  Metadata,
  Notice,
  NumberField,
  Playback,
  SearchField,
  RangeField,
  RecordGroup,
  Switch,
  TextArea,
  useInputValidity,
  useRangeField,
  useSharedRef,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { DiagramHandle } from "./diagram";
import { InteractionFeedback } from "./interaction";
import {
  handleTrack,
  sliderRange,
  type SliderRange,
} from "../contracts/slider";
import { rejectEdit, hasUnfinishedEdit } from "../contracts/form";
import {
  text,
  useChange,
  useDisplay,
  useInteractions,
  type Renderers,
} from "./display";
import { listAction } from "../contracts/bindings";

const placement = {
  minWidth: 0,
  maxWidth: "100%",
  overflowWrap: "anywhere",
} as const;

function playbackLabels(t: Translate) {
  return {
    play: t("playback.play"),
    pause: t("playback.pause"),
    previous: t("playback.previous"),
    next: t("playback.next"),
    restart: t("playback.restart"),
  };
}

function Field({
  weight,
  width,
  label,
  errors,
  errorRef,
  children,
}: {
  weight?: number;
  width?: string;
  label?: string;
  errors?: readonly string[];
  errorRef?: (element: Element | null) => void;
  children: ReactNode;
}) {
  return (
    <div style={{ ...placement, flexGrow: weight, width }}>
      <FormField label={label} error={errors?.join(" ")} errorRef={errorRef}>
        {children}
      </FormField>
    </div>
  );
}

// aria-labelledby would take precedence over the SDK's explicit name.
// Omit that override altogether when Base UI should supply the name.
function fieldName(label?: string) {
  return label ? { "aria-labelledby": undefined } : {};
}

function useRejectedEdit(
  context: ComponentContext,
  invalid: boolean,
  discard?: () => void,
) {
  const reset = useEffectEvent(() => discard?.());
  useLayoutEffect(() => {
    if (!invalid) return;
    return rejectEdit(context, reset);
  }, [context, invalid]);
}

function useNativeInput(
  context: ComponentContext,
  setValue: (value: string) => void,
) {
  const { t } = useDisplay();
  const { input, issue, discard } = useInputValidity((input) => {
    if (input.type === "number") return t("number.invalid");
    const { rangeUnderflow, rangeOverflow } = input.validity;
    if (rangeUnderflow && rangeOverflow)
      return input.type === "time"
        ? t("date.overnight", { min: input.min, max: input.max })
        : t("date.inverted");
    if (rangeUnderflow)
      return t("date.earliest", { value: input.min.replace("T", " ") });
    if (rangeOverflow)
      return t("date.latest", { value: input.max.replace("T", " ") });
    return t("date.incomplete");
  });
  useRejectedEdit(context, issue !== undefined, discard);
  return {
    issue,
    input: {
      ...input,
      onChange: (event: SyntheticEvent<HTMLInputElement>) =>
        setValue(event.currentTarget.value),
    },
  };
}

export const controls = {
  button: ({
    props,
    buildChild,
    context,
    accessibilityRef,
    validationErrorsRef,
  }) => {
    const { action } = context.componentModel.properties;
    const external = !!action?.event;
    const list = listAction(action);
    const remove = list === "remove";
    const controller = useInteractions(external);
    const { t, activeButton, setActiveButton, bindings, edit } = useDisplay();
    const permitted =
      bindings?.closed ||
      (action?.functionCall &&
        bindings?.isReady(context.componentModel.id, context.dataContext.path));
    const [failure, setFailure] = useState<"failed" | { list: string }>();
    const id = useId();
    const trigger = useRef<HTMLButtonElement>(null);
    const active = external && activeButton === id;
    useLayoutEffect(() => {
      if (!active) return;
      return () =>
        setActiveButton((value) => (value === id ? undefined : value));
    }, [active, id, setActiveButton]);
    const model = context.dataContext.dataModel;
    useLayoutEffect(() => {
      if (!failure) return;
      if (failure !== "failed")
        return effect(() => {
          if (!hasUnfinishedEdit(model, failure.list)) setFailure(undefined);
        });
      const subscription = model.subscribe("/", () => setFailure(undefined));
      return () => subscription.unsubscribe();
    }, [failure, model]);
    const disabled =
      !permitted ||
      !!props.disabled ||
      (external && (!controller || controller.blocked)) ||
      props.isValid === false;
    function activate() {
      if (disabled || (!external && !edit(context))) return;
      setFailure(undefined);
      if (external) setActiveButton(id);
      const errors = context.dataContext.surface?.onError.subscribe((error) => {
        if (
          error.code !== "EXPRESSION_ERROR" &&
          error.code !== "EXECUTION_ERROR"
        )
          return;
        const list = error.details?.unfinishedList;
        setFailure(typeof list === "string" ? { list } : "failed");
      });
      // Only argument evaluation and local writes report errors here.
      // The interaction controller owns asynchronous operation failures.
      try {
        void props.action();
      } finally {
        errors?.unsubscribe();
      }
    }
    const button = (
      <>
        <Button
          ref={useSharedRef<HTMLButtonElement>(
            remove || list === "move" ? bequeathFocus : trigger,
            accessibilityRef,
          )}
          focusableWhenDisabled={active && controller?.blocked}
          disabled={disabled}
          style={{
            flexGrow: external ? undefined : props.weight,
            height: "fit-content",
          }}
          size={props.variant === "primary" && !remove ? "md" : "sm"}
          aria-describedby={failure ? id : undefined}
          onClick={activate}
          variant={
            remove
              ? "danger-soft"
              : props.variant === "primary"
                ? "primary"
                : props.variant === "borderless"
                  ? "ghost"
                  : "tertiary"
          }
        >
          {buildChild(props.child)}
        </Button>
        {props.validationErrors?.length ? (
          <Metadata>
            <span ref={validationErrorsRef}>
              {props.validationErrors.join(" ")}
            </span>
          </Metadata>
        ) : null}
        {failure && (
          <Notice id={id} status="danger">
            {t(failure === "failed" ? "interaction.failed" : "list.unfinished")}
          </Notice>
        )}
      </>
    );
    if (!external && !context.componentModel.properties["@checks"])
      return button;
    return (
      <RecordGroup
        style={{ ...placement, flexGrow: props.weight, justifyItems: "start" }}
      >
        {button}
        {controller && active && (
          <InteractionFeedback
            controller={controller}
            trigger={trigger}
            t={t}
          />
        )}
      </RecordGroup>
    );
  },
  textField: ({ props, context, accessibilityRef, validationErrorsRef }) => {
    const change = useChange(context, props.setValue);
    const { input, issue } = useNativeInput(context, change);
    const native = useSharedRef<HTMLInputElement>(input.ref, accessibilityRef);
    const field = {
      ...fieldName(props["@accessibility"]?.label),
      value: text(props.value ?? ""),
      placeholder:
        props.placeholder === undefined ? undefined : text(props.placeholder),
      disabled: props.disabled,
    };
    return (
      <Field
        errorRef={validationErrorsRef}
        weight={props.weight}
        label={text(props.label)}
        errors={issue ? [issue] : props.validationErrors}
      >
        {props.variant === "longText" ? (
          <TextArea
            ref={accessibilityRef}
            {...field}
            onChange={(event) => change(event.target.value)}
          />
        ) : (
          <Input
            {...field}
            {...input}
            ref={native}
            type={props.variant === "number" ? "number" : "text"}
            step={props.variant === "number" ? "any" : undefined}
          />
        )}
      </Field>
    );
  },
  flow: ({ props, context, accessibilityRef, validationErrorsRef }) => {
    const change = useChange(context, props.setValue);
    const { t } = useDisplay();
    const { steps, value } = props;
    const selected =
      typeof value === "number" &&
      Number.isInteger(value) &&
      value > 0 &&
      value <= steps.length
        ? value
        : null;
    const invalid = !props.disabled && value != null && selected === null;
    const label = text(props.label);
    useRejectedEdit(context, invalid);
    return (
      <Field
        errorRef={validationErrorsRef}
        weight={props.weight}
        label={label}
        errors={
          invalid
            ? [t("number.range", { min: 1, max: steps.length })]
            : props.validationErrors
        }
      >
        <Flow
          ref={accessibilityRef}
          aria-label={props["@accessibility"]?.label}
          items={steps.map(({ label, detail }) => ({
            label,
            detail: typeof detail === "string" ? detail : undefined,
          }))}
          value={selected}
          connector={props.connector}
          disabled={props.disabled}
          onValueChange={change}
        />
        {props.playback && (
          <Playback.Controls
            label={label}
            labels={playbackLabels(t)}
            count={steps.length}
            index={(selected ?? 1) - 1}
            disabled={props.disabled || selected === null}
            onIndexChange={(index) => change(index + 1)}
          />
        )}
      </Field>
    );
  },
  checkbox: ({ props, context, accessibilityRef, validationErrorsRef }) => (
    <Field
      errorRef={validationErrorsRef}
      weight={props.weight}
      errors={props.validationErrors}
    >
      <Checkbox
        ref={accessibilityRef}
        checked={props.value === true}
        disabled={props.disabled}
        onCheckedChange={useChange(context, props.setValue)}
      >
        {text(props.label)}
      </Checkbox>
    </Field>
  ),
  switch: ({ props, context, accessibilityRef, validationErrorsRef }) => (
    <Field
      errorRef={validationErrorsRef}
      weight={props.weight}
      errors={props.validationErrors}
    >
      <Switch
        ref={accessibilityRef}
        checked={props.value === true}
        disabled={props.disabled}
        onCheckedChange={useChange(context, props.setValue)}
      >
        {text(props.label)}
      </Switch>
    </Field>
  ),
  search: ({ props, context, accessibilityRef, validationErrorsRef }) => {
    const change = useChange(context, props.setValue);
    const { t } = useDisplay();
    return (
      <Field
        errorRef={validationErrorsRef}
        weight={props.weight}
        label={text(props.label)}
        errors={props.validationErrors}
      >
        <SearchField
          ref={accessibilityRef}
          {...fieldName(props["@accessibility"]?.label)}
          placeholder={props.placeholder}
          clearLabel={t("common.clearSearch")}
          disabled={props.disabled}
          value={text(props.value ?? "")}
          onValueChange={change}
        />
      </Field>
    );
  },
  dateTimeInput: ({
    props,
    context,
    accessibilityRef,
    validationErrorsRef,
  }) => {
    const change = useChange(context, props.setValue);
    const { t } = useDisplay();
    const { input, issue } = useNativeInput(context, change);
    const [type, label] = props.enableTime
      ? props.enableDate
        ? ["datetime-local", t("date.both")]
        : ["time", t("date.time")]
      : ["date", t("date.label")];
    return (
      <Field
        errorRef={validationErrorsRef}
        weight={props.weight}
        label={props.label ?? label}
        errors={issue ? [issue] : props.validationErrors}
      >
        <Input
          {...input}
          ref={useSharedRef<HTMLInputElement>(input.ref, accessibilityRef)}
          {...fieldName(props["@accessibility"]?.label)}
          type={type}
          step={props.enableTime ? "any" : undefined}
          value={text(props.value ?? "")}
          min={props.min}
          max={props.max}
          disabled={props.disabled}
        />
      </Field>
    );
  },
  choicePicker: ({ props, context, accessibilityRef, validationErrorsRef }) => {
    const change = useChange(context, props.setValue);
    const { t, locale } = useDisplay();
    const label = props.label ?? t("choice.label");
    return (
      <div style={{ ...placement, flexGrow: props.weight }}>
        <ChoiceField
          ref={accessibilityRef}
          aria-label={props["@accessibility"]?.label}
          errorRef={validationErrorsRef}
          label={label}
          options={props.options.map((option) => ({
            value: option.value,
            label: text(option.label),
          }))}
          value={props.value ?? []}
          onValueChange={change}
          multiple={props.variant === "multipleSelection"}
          compact={props.displayStyle === "chips"}
          disabled={props.disabled}
          error={props.validationErrors?.join(" ")}
          empty={t("data.empty")}
          search={
            props.filterable
              ? {
                  label: t("choice.filter", { label }),
                  clearLabel: t("common.clearSearch"),
                  empty: t("common.noMatches"),
                  hiddenSelection: (labels) =>
                    t("choice.hidden", {
                      labels: new Intl.ListFormat(locale).format(labels),
                    }),
                }
              : undefined
          }
        />
      </div>
    );
  },
  numberField: ({ props, context, accessibilityRef, validationErrorsRef }) => {
    const { t, edit } = useDisplay();
    const label = text(props.label);
    const { min, max } = props;
    const count = props.value ?? null;
    const [rejected, setRejected] = useState<number>();
    useLayoutEffect(() => setRejected(undefined), [count]);
    const allowed = (value: number) =>
      Number.isSafeInteger(value) && value >= min && value <= max;
    const ref = useRef<HTMLInputElement>(null);
    const [partial, setPartial] = useState(false);
    const invalid =
      !props.disabled &&
      (partial || rejected !== undefined || count === null || !allowed(count));
    function discard() {
      // Base UI keeps raw input until the end of the edit.
      ref.current?.blur();
      setRejected(undefined);
    }
    useRejectedEdit(context, invalid, discard);
    return (
      <Field
        errorRef={validationErrorsRef}
        weight={props.weight}
        width="min(100%, 16rem)"
        label={label}
        errors={
          invalid ? [t("number.range", { min, max })] : props.validationErrors
        }
      >
        <NumberField
          ref={useSharedRef<HTMLInputElement>(ref, accessibilityRef)}
          {...fieldName(props["@accessibility"]?.label)}
          decreaseLabel={t("number.decrease", { label })}
          increaseLabel={t("number.increase", { label })}
          min={min}
          max={max}
          snapOnStep
          smallStep={1}
          format={{ useGrouping: false, numberingSystem: "latn" }}
          allowOutOfRange
          required
          value={rejected ?? count}
          disabled={props.disabled}
          onValueChange={(value) => {
            if (value !== null && !allowed(value)) {
              setRejected(value);
              return;
            }
            setRejected(undefined);
            // The generated numeric setter only accepts numbers. A2UI v1 removes
            // the scoped draft entry on a null write, so estimates lose their input.
            if (!edit(context)) return;
            context.dataContext.set(
              context.componentModel.properties.value["@path"],
              value,
            );
          }}
          onInputValueChange={(raw) =>
            setPartial(raw.length > 0 && !/^[0-9]+$/.test(raw))
          }
          onKeyDown={(event) => {
            if (
              (!partial && rejected === undefined) ||
              event.key !== "Escape" ||
              isImeKey(event.nativeEvent)
            )
              return;
            event.preventDefault();
            event.stopPropagation();
            discard();
            event.currentTarget.focus({ preventScroll: true });
          }}
          onPaste={(event) => event.preventBaseUIHandler()}
        />
      </Field>
    );
  },
  slider: (input) => {
    const { min, max, steps } = input.props;
    const range = sliderRange(min ?? 0, max, steps);
    return range ? <BoundSlider {...input} range={range} /> : null;
  },
} satisfies Partial<Renderers>;

function BoundSlider({
  props,
  accessibilityRef,
  validationErrorsRef,
  context,
  buildChild,
  range,
}: Parameters<Renderers["slider"]>[0] & { range: SliderRange }) {
  const change = useChange(context, props.setValue);
  const { t, locale, bindings } = useDisplay();
  // React's resolved child token is for buildChild. Admission uses model IDs.
  const diagram = context.componentModel.properties.diagram;
  const diagramReady =
    !diagram || bindings?.isReady(diagram, context.dataContext.path);
  const min = range.min;
  const value = props.value ?? min;
  const handle = props.handle;
  const label =
    props.label === undefined ? t("slider.label") : text(props.label);
  const field = useRangeField({
    scale: range,
    value: props.value,
    onValueChange: change,
    disabled: props.disabled,
    continuous: !props.steps,
    locale,
    invalidRange: (min, max) => t("slider.invalid.range", { min, max }),
    invalidStep: (lower, upper) => t("slider.invalid.step", { lower, upper }),
  });
  useRejectedEdit(context, field.invalid, field.discard);
  const active =
    Number.isFinite(props.value) && value >= min && value <= props.max;
  return (
    <div
      style={{
        ...placement,
        display: "grid",
        gridTemplateColumns: "minmax(0,1fr)",
        gap: token.layout.labelGap,
        width: props.diagram ? "100%" : "min(100%, 30rem)",
        flexGrow: props.weight,
      }}
    >
      <RangeField
        ref={accessibilityRef}
        aria-label={props["@accessibility"]?.label}
        errorRef={validationErrorsRef}
        field={field}
        label={label}
        exactLabel={t("slider.exact", { label })}
        error={props.validationErrors?.join(" ")}
      />
      {props.playback && props.steps && (
        <Playback.Controls
          label={label}
          labels={playbackLabels(t)}
          mode={props.playback}
          count={range.steps + 1}
          index={range.index(value)}
          disabled={
            !!props.disabled || field.invalid || !active || !diagramReady
          }
          onIndexChange={(index) => change(range.at(index))}
        />
      )}
      {props.diagram && (
        <DiagramHandle
          value={
            handle && active && diagramReady
              ? {
                  ...handleTrack(handle, range),
                  min,
                  max: props.max,
                  value,
                  step: range.step,
                  label,
                  disabled: props.disabled,
                  onValueChange: field.move,
                }
              : undefined
          }
        >
          {buildChild(props.diagram)}
        </DiagramHandle>
      )}
    </div>
  );
}
