import { useId, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Bell } from "@flame/icons/react";
import {
  Badge,
  Button,
  Checkbox,
  FormField,
  SearchField,
  Select,
  Switch,
  TextArea,
  ListBox,
  Label,
  vocab,
  Input,
  Tooltip,
  Icon,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import {
  foundationButtonVariants,
  foundationControlSizes,
  foundationViews as views,
} from "./foundationVariants";
import type { LabExampleProps } from "./story";

const CONTROL_STATES = [views.editable, views.disabled, views.pending] as const;
const FIELD_VARIANTS = ["primary", "secondary"] as const;
const UNREAD_NOTIFICATIONS = 3;

export function ButtonExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  if (variant === views.sizes.id) {
    return (
      <div {...stylex.props(styles.row, styles.comparison)}>
        {foundationControlSizes.map((size) => (
          <div key={size} {...stylex.props(styles.pair)}>
            <span {...stylex.props(styles.label)}>{size}</span>
            <Button size={size} variant="primary" onClick={() => observe("click", size)}>
              {copy.continue}
            </Button>
          </div>
        ))}
      </div>
    );
  }
  if (variant === views.states.id) {
    return (
      <div {...stylex.props(styles.row, styles.comparison)}>
        {CONTROL_STATES.map((state) => (
          <div key={state.id} {...stylex.props(styles.pair)}>
            <span {...stylex.props(styles.label)}>{state.title[locale]}</span>
            <Button
              disabled={state.id === views.disabled.id}
              onClick={() => observe("click", state.id)}
              variant="primary"
              isPending={state.id === views.pending.id}
            >
              {copy.continue}
            </Button>
          </div>
        ))}
      </div>
    );
  }
  return (
    <div {...stylex.props(styles.row, styles.comparison)}>
      {foundationButtonVariants.map((appearance) => (
        <div key={appearance} {...stylex.props(styles.pair)}>
          <span {...stylex.props(styles.label)}>{appearance}</span>
          <Button variant={appearance} onClick={() => observe("click", appearance)}>
            {copy.continue}
          </Button>
        </div>
      ))}
    </div>
  );
}

export function IconOnlyButtonExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [unread, setUnread] = useState(UNREAD_NOTIFICATIONS);
  const activate = (detail: string) => {
    setUnread((current) => (current === 0 ? UNREAD_NOTIFICATIONS : 0));
    observe("click", detail);
  };
  if (variant === views.states.id) {
    return (
      <div {...stylex.props(styles.row, styles.comparison)}>
        {CONTROL_STATES.map((state) => (
          <div key={state.id} {...stylex.props(styles.pair)}>
            <span {...stylex.props(styles.label)}>{state.title[locale]}</span>
            <Tooltip>
              <Button
                aria-label={copy.notifications}
                disabled={state.id === views.disabled.id}
                onClick={() => activate(state.id)}
                variant="ghost"
                isIconOnly
                isPending={state.id === views.pending.id}
              >
                <Icon glyph={Bell} />
                <UnreadBadge count={unread} />
              </Button>
              <Tooltip.Content>{copy.notifications}</Tooltip.Content>
            </Tooltip>
          </div>
        ))}
      </div>
    );
  }
  return (
    <div {...stylex.props(styles.row, styles.comparison)}>
      {foundationControlSizes.map((size) => (
        <div key={size} {...stylex.props(styles.pair)}>
          <span {...stylex.props(styles.label)}>{size}</span>
          <Tooltip>
            <Button
              aria-label={copy.notifications}
              onClick={() => activate(size)}
              variant="ghost"
              isIconOnly
              size={size}
            >
              <Icon glyph={Bell} />
              <UnreadBadge count={unread} />
            </Button>
            <Tooltip.Content>{copy.notifications}</Tooltip.Content>
          </Tooltip>
        </div>
      ))}
    </div>
  );
}

function UnreadBadge({ count }: { count: number }) {
  if (count === 0) return null;
  return (
    <Badge color="accent" variant="primary" size="sm" placement="top-right">
      {count}
    </Badge>
  );
}

export function TextFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(variant === views.states.id ? "" : copy.draft);
  const feedback = useId();
  const change = (next: string) => {
    setValue(next);
    observe("valueChange.length", next.length);
  };
  if (variant === views.states.id) {
    const invalid = value.trim().length === 0;
    return (
      <div {...stylex.props(styles.stack)}>
        <FormField label={copy.name}>
          <Input
            value={value}
            aria-describedby={invalid ? feedback : undefined}
            onChange={(event) => change(event.target.value)}
            aria-invalid={invalid || undefined}
          />
        </FormField>
        {invalid && <p id={feedback}>{copy.invalid}</p>}
        {CONTROL_STATES.map((state) => (
          <FormField key={state.id} label={state.title[locale]}>
            <Input
              value={value}
              disabled={state.id === views.disabled.id}
              onChange={(event) => change(event.target.value)}
              readOnly={state.id === views.pending.id}
              aria-disabled={state.id === views.pending.id || undefined}
            />
          </FormField>
        ))}
      </div>
    );
  }
  return (
    <div {...stylex.props(styles.stack)}>
      {FIELD_VARIANTS.map((appearance) => (
        <FormField key={appearance} label={appearance}>
          <Input
            variant={appearance}
            value={value}
            onChange={(event) => change(event.target.value)}
          />
        </FormField>
      ))}
    </div>
  );
}

export function TextAreaExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(copy.draft);
  const change = (next: string) => {
    setValue(next);
    observe("valueChange.length", next.length);
  };
  if (variant === views.autosize.id) {
    return (
      <FormField label={copy.note}>
        <TextArea
          rows={1}
          value={value}
          placeholder={copy.notePlaceholder}
          onChange={(event) => change(event.target.value)}
          {...stylex.props(vocab.autosize, styles.area)}
        />
      </FormField>
    );
  }
  if (variant === views.states.id) {
    return (
      <div {...stylex.props(styles.stack)}>
        {CONTROL_STATES.map((state) => (
          <FormField key={state.id} label={state.title[locale]}>
            <TextArea
              rows={2}
              value={value}
              disabled={state.id === views.disabled.id}
              onChange={(event) => change(event.target.value)}
              readOnly={state.id === views.pending.id}
              aria-disabled={state.id === views.pending.id || undefined}
            />
          </FormField>
        ))}
      </div>
    );
  }
  return (
    <div {...stylex.props(styles.stack)}>
      {FIELD_VARIANTS.map((appearance) => (
        <FormField key={appearance} label={appearance}>
          <TextArea
            variant={appearance}
            rows={2}
            value={value}
            onChange={(event) => change(event.target.value)}
          />
        </FormField>
      ))}
    </div>
  );
}

export function SearchExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("");
  const change = (next: string) => {
    setValue(next);
    observe("queryChange.length", next.length);
  };
  const examples = [copy.trace, copy.metrics, copy.logs].filter((label) =>
    label.toLocaleLowerCase(locale).includes(value.toLocaleLowerCase(locale)),
  );
  return (
    <div {...stylex.props(styles.stack)}>
      <SearchField
        value={value}
        onClear={() => change("")}
        disabled={variant === views.disabled.id}
      >
        <SearchField.Group>
          <SearchField.SearchIcon />
          <SearchField.Input
            onChange={(event) => change(event.target.value)}
            aria-label={copy.search}
            placeholder={copy.searchPlaceholder}
          />
          <SearchField.ClearButton aria-label={copy.clear} />
        </SearchField.Group>
      </SearchField>
      {examples.length ? (
        <ul {...stylex.props(styles.list)}>
          {examples.map((label) => (
            <li key={label}>{label}</li>
          ))}
        </ul>
      ) : (
        <p role="status">{copy.noMatches}</p>
      )}
    </div>
  );
}

export function CheckboxExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [checked, setChecked] = useState(false);
  return (
    <Checkbox
      checked={checked}
      disabled={variant === views.disabled.id}
      onCheckedChange={(next) => {
        setChecked(next);
        observe("checkedChange", next);
      }}
    >
      <Checkbox.Content>
        <Checkbox.Control>
          <Checkbox.Indicator />
        </Checkbox.Control>
        <Label>{copy.includeDetails}</Label>
      </Checkbox.Content>
    </Checkbox>
  );
}

export function SwitchExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [checked, setChecked] = useState(false);
  return (
    <div {...stylex.props(styles.row)}>
      <span>{copy.enableNotifications}</span>
      <Switch
        checked={checked}
        disabled={variant === views.disabled.id}
        onCheckedChange={(next) => {
          setChecked(next);
          observe("checkedChange", next);
        }}
      >
        <Switch.Content aria-label={copy.enableNotifications}>
          <Switch.Control>
            <Switch.Thumb />
          </Switch.Control>
        </Switch.Content>
      </Switch>
    </div>
  );
}

export function SelectExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState<string | null>(null);
  const feedback = useId();
  const invalid = variant === views.invalid.id && value === null;
  const options = [
    { value: "ready", label: copy.ready },
    { value: "review", label: copy.review },
    { value: "archived", label: copy.archived, disabled: true },
  ];
  const change = (next: string) => {
    setValue(next);
    observe("valueChange", next);
  };
  if (variant === views.styles.id)
    return (
      <div {...stylex.props(styles.stack)}>
        {FIELD_VARIANTS.map((appearance) => (
          <div key={appearance} {...stylex.props(styles.pair)}>
            <span {...stylex.props(styles.label)}>{appearance}</span>
            <Select
              placeholder={copy.status}
              variant={appearance}
              value={value}
              onValueChange={(value) => value !== null && change(value)}
              items={options}
            >
              <Select.Trigger aria-label={`${copy.status} · ${appearance}`}>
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
          </div>
        ))}
      </div>
    );
  return (
    <div {...stylex.props(styles.stack)}>
      <Select
        placeholder={copy.status}
        value={value}
        onValueChange={(value) => value !== null && change(value)}
        disabled={variant === views.disabled.id}
        invalid={invalid}
        items={options}
      >
        <Select.Trigger aria-label={copy.status} aria-describedby={invalid ? feedback : undefined}>
          <Select.Value />
          <Select.Indicator />
        </Select.Trigger>
        <Select.Popover>
          <ListBox>
            {(option) => (
              <ListBox.Item id={option.value} textValue={option.label} disabled={option.disabled}>
                {option.label}
                <ListBox.ItemIndicator />
              </ListBox.Item>
            )}
          </ListBox>
        </Select.Popover>
      </Select>
      {invalid && <p id={feedback}>{copy.selectRequired}</p>}
    </div>
  );
}
