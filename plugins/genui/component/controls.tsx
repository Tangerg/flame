import { useCallback, useId, useLayoutEffect, useState } from "react";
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
import { text, useDisplay, type Renderers } from "./display";
import { buttonAction } from "./policy";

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

// Inputs in a dialog may live outside the surface's DOM subtree.
function useNativeInput(discardEdit?: () => void) {
  const { inputs } = useDisplay();
  return useCallback(
    (input: HTMLInputElement | null) => {
      if (!input) return;
      inputs.set(input, discardEdit);
      return () => {
        inputs.delete(input);
      };
    },
    [inputs, discardEdit],
  );
}

export const controls = {
  button: ({ props, buildChild, context }) => {
    const { controller, inputs } = useDisplay();
    const action = buttonAction(context.componentModel.properties.action);
    return (
      <Button
        disabled={
          props.disabled ||
          (action === "external" && controller.blocked) ||
          props.isValid === false
        }
        style={{ flexGrow: props.weight }}
        onClick={() => {
          if (action === "reset") {
            for (const discard of inputs.values()) discard?.();
          } else if (action === "external") {
            for (const input of inputs.keys()) {
              if (
                !input.validity.valid &&
                input.getClientRects().length &&
                !input.closest("[inert], [aria-hidden=true]")
              ) {
                input.reportValidity();
                return;
              }
            }
          }
          void props.action();
        }}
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
  textField: ({ props }) => {
    const id = useId();
    const field = {
      value: text(props.value ?? ""),
      placeholder:
        props.placeholder === undefined ? undefined : text(props.placeholder),
      "aria-invalid": props.isValid === false || undefined,
      disabled: props.disabled,
      "aria-describedby": props.validationErrors?.length ? id : undefined,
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
              type={
                props.variant === "obscured"
                  ? "password"
                  : props.variant === "number"
                    ? "number"
                    : "text"
              }
              onChange={(event) => props.setValue(event.target.value)}
            />
          )}
        </FormField>
        <FieldErrors id={id} errors={props.validationErrors} />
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
  dateTimeInput: ({ props }) => {
    const { t } = useDisplay();
    const id = useId();
    const register = useNativeInput();
    const type = props.enableTime
      ? props.enableDate
        ? "datetime-local"
        : "time"
      : "date";
    return (
      <div style={{ ...fieldLayout, flexGrow: props.weight }}>
        <FormField label={props.label ?? t("date.label")}>
          <Input
            ref={register}
            type={type}
            value={text(props.value ?? "")}
            onChange={(event) => props.setValue(event.target.value)}
            min={props.min}
            max={props.max}
            disabled={props.disabled}
            aria-invalid={props.isValid === false || undefined}
            aria-describedby={props.validationErrors?.length ? id : undefined}
          />
        </FormField>
        <FieldErrors id={id} errors={props.validationErrors} />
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
  slider: ({ props }) => {
    const { t } = useDisplay();
    const id = useId();
    const min = props.min ?? 0;
    const value = props.value ?? min;
    const step = props.steps ? (props.max - min) / props.steps : "any";
    const label =
      props.label === undefined ? t("slider.label") : text(props.label);
    const [edit, setEdit] = useState<{
      text: string;
      error: "range" | "step";
    }>();
    const discardEdit = useCallback(() => setEdit(undefined), []);
    const register = useNativeInput(discardEdit);
    useLayoutEffect(discardEdit, [discardEdit, value]);
    const apply = (input: HTMLInputElement) => {
      if (!input.validity.valid || !Number.isFinite(input.valueAsNumber))
        return false;
      props.setValue(input.valueAsNumber);
      setEdit(undefined);
      return true;
    };
    const issue = (input: HTMLInputElement) =>
      input.validity.stepMismatch ? "step" : "range";
    const invalid = props.isValid === false;
    const errors = props.validationErrors ?? [];
    const describedBy =
      [errors.length ? id : undefined, edit?.error ? `${id}-exact` : undefined]
        .filter(Boolean)
        .join(" ") || undefined;
    return (
      <div style={{ ...fieldLayout, maxWidth: "24rem" }}>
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
                  aria-describedby={errors.length ? id : undefined}
                />
              </Slider.Track>
            </Slider>
            <Input
              ref={register}
              disabled={props.disabled}
              type="number"
              aria-label={t("slider.exact", { label })}
              aria-describedby={describedBy}
              min={min}
              max={props.max}
              step={step}
              required
              value={edit?.text ?? value}
              style={{ width: "100%", textAlign: "end" }}
              onChange={(event) => {
                const input = event.currentTarget;
                if (apply(input)) return;
                setEdit({ text: input.value, error: issue(input) });
              }}
              onKeyDown={(event) => {
                if (
                  !edit ||
                  event.key !== "Escape" ||
                  isImeKey(event.nativeEvent)
                )
                  return;
                event.preventDefault();
                event.stopPropagation();
                setEdit(undefined);
              }}
              aria-invalid={invalid || edit?.error !== undefined || undefined}
            />
          </div>
        </FormGroup>
        <FieldErrors id={id} errors={errors} />
        {edit?.error && (
          <FieldErrors
            id={`${id}-exact`}
            errors={[
              t(`slider.invalid.${edit.error}`, { min, max: props.max }),
            ]}
          />
        )}
      </div>
    );
  },
} satisfies Partial<Renderers>;
