import {
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type { ComponentContext } from "@a2ui/web_core";
import {
  Button,
  Checkbox,
  ChoiceList,
  ChoiceOption,
  FormField,
  FormGroup,
  Input,
  isImeKey,
  Label,
  NumberField,
  SearchField,
  Slider,
  Switch,
  TextArea,
  SegmentedControl,
  ToggleButton,
  ToggleButtonGroup,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { DiagramHandle } from "./diagram";
import { handleTrack, sliderRange } from "../contracts/slider";
import { Playback } from "./playback";
import { rejectEdit } from "../contracts/validation";
import { text, useDisplay, useInteractions, type Renderers } from "./display";
import {
  BUILTIN_ACTIONS,
  externalAction,
  listAction,
} from "../contracts/policy";

const placement = {
  minWidth: 0,
  maxWidth: "100%",
  overflowWrap: "anywhere",
} as const;

/** A generated field with whatever its checks found wrong. */
function Field({
  weight,
  width,
  label,
  errors,
  children,
}: {
  weight?: number;
  width?: string;
  label?: string;
  errors?: readonly string[];
  children: ReactNode;
}) {
  const { preview } = useDisplay();
  return (
    <div style={{ ...placement, flexGrow: weight, width }}>
      <FormField label={label} error={preview ? undefined : errors?.join(" ")}>
        {children}
      </FormField>
    </div>
  );
}

function useInputValidity(
  context: ComponentContext,
  validate: (input: HTMLInputElement) => string | undefined = (input) =>
    input.validity.valid ? undefined : input.validationMessage,
  discard?: (input: HTMLInputElement | null) => void,
) {
  const ref = useRef<HTMLInputElement>(null);
  const [issue, setIssue] = useState<string>();
  const invalid = issue !== undefined;
  const reset = useEffectEvent(() => {
    // Reset also drops incomplete native input when the accepted value did not change.
    if (ref.current?.validity.badInput) ref.current.value = "";
    discard?.(ref.current);
    setIssue(undefined);
  });
  function check(input: HTMLInputElement) {
    const message = validate(input);
    setIssue(message);
    return message === undefined;
  }
  // Bounds and disabled state can change through bindings without an input event.
  useLayoutEffect(() => {
    if (ref.current) check(ref.current);
  });
  useLayoutEffect(() => {
    if (!invalid) return;
    const clear = rejectEdit(context);
    const subscription = context.dataContext.surface?.onAction.subscribe(
      (action) => {
        if (action.name === BUILTIN_ACTIONS.resetDraft) reset();
      },
    );
    return () => {
      subscription?.unsubscribe();
      clear();
    };
  }, [context, invalid]);
  return { ref, issue, check };
}

export const controls = {
  button: ({ props, buildChild, context }) => {
    const { action } = context.componentModel.properties;
    const external = externalAction(action) !== undefined;
    const remove = listAction(action) === "remove";
    const controller = useInteractions(external);
    const { t } = useDisplay();
    const [failure, setFailure] = useState<string>();
    const id = useId();
    const model = context.dataContext.dataModel;
    useLayoutEffect(() => {
      if (!failure) return;
      const subscription = model.subscribe("/", () => setFailure(undefined));
      return () => subscription.unsubscribe();
    }, [failure, model]);
    function activate() {
      setFailure(undefined);
      const errors = context.dataContext.surface?.onError.subscribe((error) => {
        if (
          error.code !== "EXPRESSION_ERROR" &&
          error.code !== "EXECUTION_ERROR"
        )
          return;
        setFailure(
          t(
            error.details?.unfinished
              ? "list.unfinished"
              : "interaction.failed",
          ),
        );
      });
      // Only argument evaluation and local writes report errors here.
      // The interaction controller owns asynchronous operation failures.
      try {
        void props.action();
      } finally {
        errors?.unsubscribe();
      }
    }
    return (
      <>
        <Button
          disabled={
            props.disabled ||
            (external && (!controller || controller.blocked)) ||
            props.isValid === false
          }
          style={{ flexGrow: props.weight }}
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
        {failure && (
          <span
            id={id}
            role="alert"
            style={{
              ...placement,
              color: token.color.dangerSoftForeground,
              fontSize: token.fontSize.uiSm,
            }}
          >
            {failure}
          </span>
        )}
      </>
    );
  },
  textField: ({ props, context }) => {
    const { ref, issue, check } = useInputValidity(context);
    const field = {
      value: text(props.value ?? ""),
      placeholder:
        props.placeholder === undefined ? undefined : text(props.placeholder),
      disabled: props.disabled,
    };
    return (
      <Field
        weight={props.weight}
        label={text(props.label)}
        errors={issue ? [issue] : props.validationErrors}
      >
        {props.variant === "longText" ? (
          <TextArea
            {...field}
            onChange={(event) => props.setValue(event.target.value)}
          />
        ) : (
          <Input
            {...field}
            ref={ref}
            type={props.variant === "number" ? "number" : "text"}
            step={props.variant === "number" ? "any" : undefined}
            onChange={(event) => {
              check(event.currentTarget);
              props.setValue(event.currentTarget.value);
            }}
          />
        )}
      </Field>
    );
  },
  checkbox: ({ props }) => (
    <Field weight={props.weight} errors={props.validationErrors}>
      <Checkbox
        checked={props.value === true}
        disabled={props.disabled}
        onCheckedChange={props.setValue}
      >
        {text(props.label)}
      </Checkbox>
    </Field>
  ),
  switch: ({ props }) => (
    <Field weight={props.weight} errors={props.validationErrors}>
      <Switch
        checked={props.value === true}
        disabled={props.disabled}
        onCheckedChange={props.setValue}
      >
        {text(props.label)}
      </Switch>
    </Field>
  ),
  search: ({ props }) => {
    const { t } = useDisplay();
    return (
      <Field
        weight={props.weight}
        label={text(props.label)}
        errors={props.validationErrors}
      >
        <SearchField
          placeholder={props.placeholder}
          clearLabel={t("common.clearSearch")}
          disabled={props.disabled}
          value={text(props.value ?? "")}
          onValueChange={props.setValue}
        />
      </Field>
    );
  },
  dateTimeInput: ({ props, context }) => {
    const { t } = useDisplay();
    const { ref, issue, check } = useInputValidity(context);
    const type = props.enableTime
      ? props.enableDate
        ? "datetime-local"
        : "time"
      : "date";
    return (
      <Field
        weight={props.weight}
        label={props.label ?? t("date.label")}
        errors={issue ? [issue] : props.validationErrors}
      >
        <Input
          ref={ref}
          type={type}
          value={text(props.value ?? "")}
          onChange={(event) => {
            check(event.currentTarget);
            props.setValue(event.currentTarget.value);
          }}
          min={props.min}
          max={props.max}
          disabled={props.disabled}
        />
      </Field>
    );
  },
  choicePicker: ({ props }) => {
    const { t, preview } = useDisplay();
    const [search, setSearch] = useState("");
    const multiple = props.variant === "multipleSelection";
    const value = props.value ?? [];
    const label = props.label ?? t("choice.label");
    const matches = props.options.filter((option) =>
      text(option.label)
        .toLocaleLowerCase()
        .includes(search.trim().toLocaleLowerCase()),
    );
    return (
      <div style={{ ...placement, flexGrow: props.weight }}>
        <FormGroup
          label={label}
          error={preview ? undefined : props.validationErrors?.join(" ")}
        >
          {props.filterable && (
            <SearchField
              aria-label={t("choice.filter")}
              clearLabel={t("common.clearSearch")}
              disabled={props.disabled}
              value={search}
              onValueChange={setSearch}
            />
          )}
          {!matches.length ? (
            t("data.empty")
          ) : props.displayStyle === "chips" && !multiple ? (
            <SegmentedControl
              aria-label={label}
              value={value[0] ?? null}
              onValueChange={(next) =>
                props.setValue(next === null ? [] : [next])
              }
              disabled={props.disabled}
              size="sm"
            >
              {matches.map((option) => (
                <SegmentedControl.Item key={option.value} value={option.value}>
                  {text(option.label)}
                </SegmentedControl.Item>
              ))}
            </SegmentedControl>
          ) : props.displayStyle === "chips" ? (
            <ToggleButtonGroup
              aria-label={label}
              value={value}
              multiple
              onValueChange={props.setValue}
              disabled={props.disabled}
              isDetached
              size="sm"
              style={{
                flexWrap: "wrap",
                justifyContent: "start",
                maxWidth: "100%",
              }}
            >
              {matches.map((option) => (
                <ToggleButton key={option.value} value={option.value}>
                  {text(option.label)}
                </ToggleButton>
              ))}
            </ToggleButtonGroup>
          ) : (
            <ChoiceList
              bleed={false}
              aria-label={label}
              value={value}
              values={props.options.map((option) => option.value)}
              multiple={multiple}
              onValueChange={props.setValue}
              disabled={props.disabled}
            >
              {matches.map((option) => (
                <ChoiceOption
                  key={option.value}
                  value={option.value}
                  label={text(option.label)}
                  multiple={multiple}
                  selected={value.includes(option.value)}
                >
                  {text(option.label)}
                </ChoiceOption>
              ))}
            </ChoiceList>
          )}
        </FormGroup>
      </div>
    );
  },
  numberField: ({ props, context }) => {
    const { t } = useDisplay();
    const label = text(props.label);
    const { min, max } = props;
    const count = props.value ?? null;
    const [rejected, setRejected] = useState<number>();
    useLayoutEffect(() => setRejected(undefined), [count]);
    const allowed = (value: number) =>
      Number.isSafeInteger(value) && value >= min && value <= max;
    function discard(input: HTMLInputElement | null) {
      // Base UI keeps the raw text authoritative until editing ends.
      input?.blur();
      setRejected(undefined);
    }
    const { ref, issue, check } = useInputValidity(
      context,
      (input) =>
        input.disabled ||
        (/^[0-9]+$/.test(input.value) && allowed(Number(input.value)))
          ? undefined
          : t("number.range", { min, max }),
      discard,
    );
    return (
      <Field
        weight={props.weight}
        width="min(100%, 16rem)"
        label={label}
        errors={issue ? [issue] : props.validationErrors}
      >
        <NumberField
          ref={ref}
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
            context.dataContext.set(
              context.componentModel.properties.value["@path"],
              value,
            );
          }}
          onChange={(event) => {
            check(event.currentTarget);
          }}
          onKeyDown={(event) => {
            if (
              rejected === undefined ||
              event.key !== "Escape" ||
              isImeKey(event.nativeEvent)
            )
              return;
            event.preventDefault();
            event.stopPropagation();
            discard(event.currentTarget);
          }}
          onPaste={(event) => event.preventBaseUIHandler()}
        />
      </Field>
    );
  },
  slider: ({ props, context, buildChild }) => {
    const { t, preview } = useDisplay();
    const min = props.min ?? 0;
    const value = props.value ?? min;
    const range = sliderRange(min, props.max, props.steps);
    const handle = props.handle;
    const label =
      props.label === undefined ? t("slider.label") : text(props.label);
    const [edit, setEdit] = useState<string>();
    useLayoutEffect(() => setEdit(undefined), [value]);
    const { ref, issue, check } = useInputValidity(
      context,
      (input) =>
        input.validity.valid
          ? undefined
          : t(
              input.validity.stepMismatch
                ? "slider.invalid.step"
                : "slider.invalid.range",
              { min, max: props.max },
            ),
      () => setEdit(undefined),
    );
    const errors = issue ? [issue] : props.validationErrors;
    const error = preview ? undefined : errors?.join(" ");
    if (!range) return null;
    function move(next: number) {
      if (!range || !Number.isFinite(next)) return;
      props.setValue(range.at(range.index(next)));
      setEdit(undefined);
    }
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
        {props.diagram && (
          <DiagramHandle
            value={
              handle && active
                ? {
                    ...handleTrack(handle, range),
                    min,
                    max: props.max,
                    value,
                    step: range.step,
                    label,
                    disabled: props.disabled,
                    onValueChange: move,
                  }
                : undefined
            }
          >
            {buildChild(props.diagram)}
          </DiagramHandle>
        )}
        <FormGroup label={label} error={error}>
          <div
            style={{
              display: "grid",
              gridTemplateColumns:
                "minmax(0, 1fr) clamp(min(40%, 6em), 30%, 9em)",
              gap: token.space.s2,
              alignItems: "center",
            }}
          >
            <Slider
              aria-label={label}
              min={min}
              max={props.max}
              step={range.step}
              value={value}
              disabled={props.disabled}
              onValueChange={move}
            />
            <Input
              ref={ref}
              disabled={props.disabled}
              type="number"
              aria-label={t("slider.exact", { label })}
              min={min}
              max={props.max}
              step={props.steps ? range.step : "any"}
              required
              value={edit ?? props.value ?? ""}
              style={{
                width: "100%",
                textAlign: "end",
                fontVariantNumeric: "tabular-nums",
              }}
              onChange={(event) => {
                const input = event.currentTarget;
                if (!check(input)) {
                  setEdit(input.value);
                  return;
                }
                if (props.steps) move(input.valueAsNumber);
                else {
                  props.setValue(input.valueAsNumber);
                  setEdit(undefined);
                }
              }}
              onKeyDown={(event) => {
                if (
                  edit === undefined ||
                  event.key !== "Escape" ||
                  isImeKey(event.nativeEvent)
                )
                  return;
                event.preventDefault();
                event.stopPropagation();
                setEdit(undefined);
              }}
              aria-invalid={Boolean(error) || undefined}
            />
          </div>
        </FormGroup>
        {props.playback && props.steps && (
          <Playback
            mode={props.playback}
            range={range}
            value={value}
            disabled={!!props.disabled || !!issue || !active}
            onChange={props.setValue}
          />
        )}
      </div>
    );
  },
} satisfies Partial<Renderers>;
