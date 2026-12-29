import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Bell } from "@flame/icons/react";
import {
  Badge,
  Button,
  Checkbox,
  ColorField,
  ColorPalette,
  CommitField,
  Dropdown,
  FileField,
  FolderField,
  FormField,
  SavedValueField,
  type SavedValueChange,
  SearchField,
  SecretField,
  Select,
  SplitButton,
  SuggestField,
  Switch,
  TextArea,
  TimeField,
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
const FOLDERS = ["orbit-notes", "orbit-notes/tasks/tidy", "design tokens"].map((path) => ({
  value: `/Users/ada/Projects/${path}`,
}));
const UNREAD_NOTIFICATIONS = 3;
const OWNER_ANSWERS_MS = 2000;

const delay = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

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

export function SplitButtonExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  return (
    <SplitButton
      disabled={variant === views.disabled.id}
      isPending={variant === views.pending.id}
      onClick={() => observe("click", "open")}
      menuLabel={copy.actions}
      menu={(["duplicate", "remove"] as const).map((action) => (
        <Dropdown.Item key={action} onClick={() => observe("select", action)}>
          {copy[action]}
        </Dropdown.Item>
      ))}
    >
      {copy.open}
    </SplitButton>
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

export function InputExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(variant === views.states.id ? "" : copy.draft);
  const change = (next: string) => {
    setValue(next);
    observe("valueChange.length", next.length);
  };
  if (variant === views.states.id) {
    return (
      <div {...stylex.props(styles.stack)}>
        <FormField label={copy.name} error={value.trim() ? undefined : copy.invalid}>
          <Input value={value} onChange={(event) => change(event.target.value)} />
        </FormField>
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
          {...stylex.props(styles.area)}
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

export function CommitFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const numeric = variant === views.numeric.id;
  const multiline = variant === views.multiline.id;
  const [value, setValue] = useState<string>(
    numeric ? "3" : multiline ? copy.draft : copy.ownerValue,
  );
  return (
    <CommitField
      label={numeric ? copy.printCopies : multiline ? copy.note : copy.name}
      value={value}
      readOnly={variant === views.readOnly.id}
      type={numeric ? "number" : multiline ? "multiline" : "text"}
      validate={(text) => {
        if (numeric) {
          const n = Number(text);
          if (!Number.isInteger(n) || n < 1 || n > 12) return copy.printBounds;
        } else if (!multiline && !text.trim()) return copy.invalid;
      }}
      onCommit={(next) => {
        setValue(next);
        observe("commit.length", next.length);
      }}
    />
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
        aria-label={copy.search}
        placeholder={copy.searchPlaceholder}
        clearLabel={copy.clear}
        disabled={variant === views.disabled.id}
        value={value}
        onValueChange={change}
      />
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

export function FileFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [file, setFile] = useState<File | undefined>(
    () => new File([new Uint8Array(48_200)], copy.sampleFile),
  );
  return (
    <FormField
      label={copy.file}
      error={variant === views.invalid.id ? copy.fileRejected : undefined}
    >
      <FileField
        accept=".xlsx"
        placeholder={copy.chooseFile}
        clearLabel={copy.removeFile}
        locale={locale}
        disabled={variant === views.disabled.id}
        value={file}
        onValueChange={(next) => {
          setFile(next);
          observe("valueChange", next?.name ?? null);
        }}
      />
    </FormField>
  );
}

export function SuggestFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("");
  return (
    <FormField
      label={copy.folder}
      error={variant === views.invalid.id ? copy.folderMissing : undefined}
    >
      <SuggestField
        suggestions={FOLDERS}
        placeholder={copy.folderPlaceholder}
        disabled={variant === views.disabled.id}
        value={value}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
    </FormField>
  );
}

export function SecretFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const stored = variant === views.stored.id;
  const sample = "sample-only-6048";
  const [value, setValue] = useState(stored ? "" : sample);
  return (
    <FormField
      label={copy.secretKey}
      error={variant === views.invalid.id && value === sample ? copy.secretRejected : undefined}
    >
      <SecretField
        showLabel={copy.showEntered}
        hideLabel={copy.hideEntered}
        value={value}
        placeholder={stored ? copy.secretSaved : undefined}
        disabled={variant === views.disabled.id}
        onChange={(event) => {
          setValue(event.currentTarget.value);
          observe("hasValue", Boolean(event.currentTarget.value));
        }}
      />
    </FormField>
  );
}

export function SavedValueFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [change, setChange] = useState<SavedValueChange | undefined>(
    variant === views.removeSaved.id ? { op: "clear" } : undefined,
  );
  return (
    <SavedValueField
      {...(variant === views.savedText.id
        ? { label: copy.address, saved: "https://example.org/archive" }
        : {
            label: copy.secretKey,
            saved: true,
            secret: { showLabel: copy.showEntered, hideLabel: copy.hideEntered },
            placeholder: copy.secretSaved,
          })}
      labels={{ clear: copy.clearSaved, keep: copy.keepSaved, cleared: copy.removedOnSave }}
      disabled={variant === views.disabled.id}
      change={change}
      onChange={(next) => {
        setChange(next);
        observe("change", next?.op ?? "keep");
      }}
    />
  );
}

export function FolderFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const paths =
    variant === views.empty.id
      ? []
      : variant === views.folderTwins.id
        ? [
            "/survey/east/archive/photos",
            "/survey/west/archive/photos",
            "/survey/east/archive/photos",
            "/survey/maps",
          ]
        : variant === views.unicode.id
          ? [
              "D:\\实地观察\\东岸\\笔记",
              "D:\\实地观察\\西岸\\笔记",
              "/survey/النهر/غروب الشمس",
              "/",
            ]
          : FOLDERS.map((folder) => folder.value);
  const [value, setValue] = useState(
    variant === views.invalid.id ? "/survey/lost" : variant === views.disabled.id ? paths[0]! : "",
  );
  return (
    <FolderField
      label={copy.folder}
      paths={paths}
      placeholder={copy.folderPlaceholder}
      error={
        variant === views.invalid.id && value === "/survey/lost" ? copy.folderMissing : undefined
      }
      disabled={variant === views.disabled.id}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("valueChange", next);
      }}
    />
  );
}

export function TimeFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("09:10");
  return (
    <FormField label={copy.time}>
      <TimeField
        locale={locale}
        disabled={variant === views.disabled.id}
        value={value}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
    </FormField>
  );
}

export function ColorPaletteExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(variant === views.custom.id ? "#A45227" : "#007D76");
  const options = [
    { value: "#007d76", label: copy.teal },
    { value: "#235ad3", label: copy.blue },
    { value: "#8144bc", label: copy.violet },
    { value: "#cd4471", label: copy.rose },
  ];
  if (variant === views.wrapped.id) {
    options.push(
      { value: "#b03222", label: copy.red },
      { value: "#ec8324", label: copy.orange },
      { value: "#f5cb4a", label: copy.gold },
      { value: "#589131", label: copy.green },
      { value: "#22262b", label: copy.charcoal },
      { value: "#ffffff", label: copy.white },
    );
  }
  return (
    <ColorPalette
      label={copy.color}
      hexLabel={copy.hexValue}
      pickLabel={copy.pickColor}
      value={value}
      options={options}
      onValueChange={(next) => {
        setValue(next);
        observe("valueChange", next);
      }}
    />
  );
}

export function ColorFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("#0f1117");
  return (
    <FormField
      label={copy.color}
      error={variant === views.invalid.id ? copy.colorUnreadable : undefined}
    >
      <ColorField
        pickLabel={copy.pickColor}
        disabled={variant === views.disabled.id}
        value={value}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
    </FormField>
  );
}

export function CheckboxExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [checked, setChecked] = useState(false);
  return (
    <Checkbox
      disabled={variant === views.disabled.id}
      checked={checked}
      onCheckedChange={(next) => {
        setChecked(next);
        observe("checkedChange", next);
      }}
    >
      {copy.includeDetails}
    </Checkbox>
  );
}

export function SwitchExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [checked, setChecked] = useState(false);
  return (
    <Switch
      disabled={variant === views.disabled.id}
      checked={checked}
      onCheckedChange={async (next) => {
        if (variant === views.pending.id) await delay(OWNER_ANSWERS_MS);
        setChecked(next);
        observe("checkedChange", next);
      }}
    >
      {copy.enableNotifications}
    </Switch>
  );
}

const TIME_ZONES = Intl.supportedValuesOf("timeZone").map((zone) => ({
  value: zone,
  label: zone.replaceAll("_", " "),
}));

export function SelectExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState<string | null>(null);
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
              aria-label={`${copy.status} · ${appearance}`}
              placeholder={copy.status}
              variant={appearance}
              value={value}
              onValueChange={change}
              options={options}
            />
          </div>
        ))}
      </div>
    );
  if (variant === views.searched.id)
    return (
      <FormField label={copy.timeZone}>
        <Select
          placeholder={copy.timeZone}
          value={value}
          onValueChange={change}
          options={TIME_ZONES}
          search={{ label: copy.search, empty: copy.noMatches }}
        />
      </FormField>
    );
  const missing = variant === views.invalid.id && value === null;
  return (
    <FormField label={copy.status} error={missing ? copy.selectRequired : undefined}>
      <Select
        placeholder={copy.status}
        disabled={variant === views.disabled.id}
        value={value}
        onValueChange={change}
        options={options}
      />
    </FormField>
  );
}
