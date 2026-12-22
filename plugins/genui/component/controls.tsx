import {
  useEffectEvent,
  useId,
  useLayoutEffect,
  useRef,
  useState,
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
  SearchField,
  Slider,
  Switch,
  TextArea,
  ToggleButton,
  ToggleButtonGroup,
} from "@flame/ui";
import * as token from "@flame/ui/tokens.stylex";
import { rejectEdit } from "../contracts/validation";
import { text, useDisplay, useInteractions, type Renderers } from "./display";
import { BUILTIN_ACTIONS, externalAction } from "../contracts/policy";

const fieldLayout = {
  display: "grid",
  gap: token.layout.labelGap,
  minWidth: 0,
};

function FieldErrors({
  id,
  errors,
}: {
  id: string;
  errors?: readonly string[];
}) {
  if (!errors?.length) return null;
  return (
    <span
      id={id}
      role="alert"
      style={{
        color: token.color.dangerSoftForeground,
        fontSize: token.fontSize.uiSm,
        overflowWrap: "anywhere",
      }}
    >
      {errors.join(" ")}
    </span>
  );
}

function Filter({
  label,
  value,
  onChange,
  disabled,
  placeholder,
  description,
  invalid,
}: {
  label: string;
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  placeholder?: string;
  description?: string;
  invalid?: boolean;
}) {
  const { t } = useDisplay();
  return (
    <SearchField
      value={value}
      onValueChange={onChange}
      disabled={disabled}
      invalid={invalid}
    >
      <Label>{label}</Label>
      <SearchField.Group>
        <SearchField.SearchIcon />
        <SearchField.Input
          aria-label={label}
          aria-describedby={description}
          placeholder={placeholder}
        />
        <SearchField.ClearButton aria-label={t("search.clear")} />
      </SearchField.Group>
    </SearchField>
  );
}

function useInputValidity(
  context: ComponentContext,
  describe = (input: HTMLInputElement) => input.validationMessage,
  discard?: () => void,
) {
  const ref = useRef<HTMLInputElement>(null);
  const [issue, setIssue] = useState<string>();
  const invalid = issue !== undefined;
  const reset = useEffectEvent(() => {
    // Reset also drops incomplete native input when the accepted value did not change.
    if (ref.current?.validity.badInput) ref.current.value = "";
    discard?.();
    setIssue(undefined);
  });
  function check(input: HTMLInputElement) {
    const valid = input.validity.valid;
    setIssue(valid ? undefined : describe(input));
    return valid;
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
    const external =
      externalAction(context.componentModel.properties.action) !== undefined;
    const controller = useInteractions(external);
    return (
      <Button
        disabled={
          props.disabled ||
          (external && (!controller || controller.blocked)) ||
          props.isValid === false
        }
        style={{ flexGrow: props.weight }}
        onClick={() => void props.action()}
        variant={
          props.variant === "primary"
            ? "primary"
            : props.variant === "borderless"
              ? "ghost"
              : "tertiary"
        }
      >
        {buildChild(props.child)}
      </Button>
    );
  },
  textField: ({ props, context }) => {
    const id = useId();
    const value = text(props.value ?? "");
    const { ref, issue, check } = useInputValidity(context);
    const errors = issue ? [issue] : props.validationErrors;
    const field = {
      value,
      placeholder:
        props.placeholder === undefined ? undefined : text(props.placeholder),
      "aria-invalid": props.isValid === false || !!issue || undefined,
      disabled: props.disabled,
      "aria-describedby": errors?.length ? id : undefined,
    };
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <FormField label={text(props.label)}>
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
        </FormField>
        <FieldErrors id={id} errors={errors} />
      </div>
    );
  },
  checkbox: ({ props }) => {
    const id = useId();
    const errors = props.validationErrors ?? [];
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <FormField>
          <Checkbox
            checked={props.value === true}
            disabled={props.disabled}
            onCheckedChange={props.setValue}
          >
            <Checkbox.Content aria-describedby={errors.length ? id : undefined}>
              <Checkbox.Control>
                <Checkbox.Indicator />
              </Checkbox.Control>
              <Label>{text(props.label)}</Label>
            </Checkbox.Content>
          </Checkbox>
        </FormField>
        <FieldErrors id={id} errors={errors} />
      </div>
    );
  },

  switch: ({ props }) => {
    const id = useId();
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <Switch
          checked={props.value === true}
          disabled={props.disabled}
          onCheckedChange={props.setValue}
        >
          <Switch.Content
            aria-describedby={props.validationErrors?.length ? id : undefined}
          >
            <Switch.Control>
              <Switch.Thumb />
            </Switch.Control>
            <Label>{text(props.label)}</Label>
          </Switch.Content>
        </Switch>
        <FieldErrors id={id} errors={props.validationErrors} />
      </div>
    );
  },
  search: ({ props }) => {
    const id = useId();
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <Filter
          label={text(props.label)}
          value={text(props.value ?? "")}
          placeholder={props.placeholder}
          onChange={props.setValue}
          disabled={props.disabled}
          invalid={props.isValid === false}
          description={props.validationErrors?.length ? id : undefined}
        />
        <FieldErrors id={id} errors={props.validationErrors} />
      </div>
    );
  },
  dateTimeInput: ({ props, context }) => {
    const { t } = useDisplay();
    const id = useId();
    const value = text(props.value ?? "");
    const { ref, issue, check } = useInputValidity(context);
    const errors = issue ? [issue] : props.validationErrors;
    const type = props.enableTime
      ? props.enableDate
        ? "datetime-local"
        : "time"
      : "date";
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <FormField label={props.label ?? t("date.label")}>
          <Input
            ref={ref}
            type={type}
            value={value}
            onChange={(event) => {
              check(event.currentTarget);
              props.setValue(event.currentTarget.value);
            }}
            min={props.min}
            max={props.max}
            disabled={props.disabled}
            aria-invalid={props.isValid === false || !!issue || undefined}
            aria-describedby={errors?.length ? id : undefined}
          />
        </FormField>
        <FieldErrors id={id} errors={errors} />
      </div>
    );
  },
  choicePicker: ({ props }) => {
    const { t } = useDisplay();
    const id = useId();
    const labelId = useId();
    const [search, setSearch] = useState("");
    const multiple = props.variant === "multipleSelection";
    const value = props.value ?? [];
    const matches = props.options.filter((option) =>
      text(option.label)
        .toLocaleLowerCase()
        .includes(search.trim().toLocaleLowerCase()),
    );
    const description = props.validationErrors?.length ? id : undefined;
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <Label id={labelId}>{props.label ?? t("choice.label")}</Label>
        {props.filterable && (
          <Filter
            label={t("choice.filter")}
            value={search}
            onChange={setSearch}
            disabled={props.disabled}
          />
        )}
        {!matches.length ? (
          t("data.empty")
        ) : props.displayStyle === "chips" ? (
          <ToggleButtonGroup
            aria-labelledby={labelId}
            aria-describedby={description}
            value={value}
            multiple={multiple}
            disallowEmptySelection={!multiple}
            onValueChange={props.setValue}
            disabled={props.disabled}
            isDetached
            style={{ flexWrap: "wrap" }}
          >
            {matches.map((option) => (
              <ToggleButton key={option.value} value={option.value}>
                {text(option.label)}
              </ToggleButton>
            ))}
          </ToggleButtonGroup>
        ) : (
          <ChoiceList
            labelledBy={labelId}
            describedBy={description}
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
        <FieldErrors id={id} errors={props.validationErrors} />
      </div>
    );
  },
  slider: ({ props, context }) => {
    const { t } = useDisplay();
    const id = useId();
    const min = props.min ?? 0;
    const value = props.value ?? min;
    const step = props.steps ? (props.max - min) / props.steps : "any";
    const label =
      props.label === undefined ? t("slider.label") : text(props.label);
    const [edit, setEdit] = useState<string>();
    useLayoutEffect(() => setEdit(undefined), [value]);
    const { ref, issue, check } = useInputValidity(
      context,
      (input) =>
        t(
          input.validity.stepMismatch
            ? "slider.invalid.step"
            : "slider.invalid.range",
          { min, max: props.max },
        ),
      () => setEdit(undefined),
    );
    const invalid = props.isValid === false || !!issue;
    const errors = issue ? [issue] : props.validationErrors;
    const describedBy = errors?.length ? id : undefined;
    return (
      <div
        style={{
          ...fieldLayout,
          width: "min(100%, 24rem)",
          flexGrow: props.weight,
        }}
      >
        <FormGroup label={label}>
          <div
            style={{
              display: "grid",
              gridTemplateColumns: "minmax(0, 1fr) minmax(0, min(40%, 8em))",
              gap: token.space.s2,
              alignItems: "center",
            }}
          >
            <Slider
              min={min}
              max={props.max}
              step={step === "any" ? (props.max - min) / 1000 : step}
              value={value}
              disabled={props.disabled}
              onValueChange={(next) => {
                props.setValue(next);
                setEdit(undefined);
              }}
            >
              <Slider.Track>
                <Slider.Fill />
                <Slider.Thumb
                  aria-label={label}
                  aria-invalid={invalid || undefined}
                  aria-describedby={describedBy}
                />
              </Slider.Track>
            </Slider>
            <Input
              ref={ref}
              disabled={props.disabled}
              type="number"
              aria-label={t("slider.exact", { label })}
              aria-describedby={describedBy}
              min={min}
              max={props.max}
              step={step}
              required
              value={edit ?? value}
              style={{ width: "100%", textAlign: "end" }}
              onChange={(event) => {
                const input = event.currentTarget;
                if (!check(input)) {
                  setEdit(input.value);
                  return;
                }
                props.setValue(input.valueAsNumber);
                setEdit(undefined);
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
              aria-invalid={invalid || undefined}
            />
          </div>
        </FormGroup>
        <FieldErrors id={id} errors={errors} />
      </div>
    );
  },
} satisfies Partial<Renderers>;
