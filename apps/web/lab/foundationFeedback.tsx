import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Bell } from "@flame/icons/react";
import {
  Button,
  CapacityButton,
  EmptyState,
  FormField,
  Meter,
  NumberField,
  ProgressBar,
  RecordMeta,
  SegmentedControl,
  Slider,
  Steps,
  Chip,
  ToggleButtonGroup,
  ToggleButton,
  vocab,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationTones, foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const INITIAL_PROGRESS = 40;
const STEPPED_INCREMENT = 10;
const BAR_SIZES = ["sm", "md"] as const;
const SHARES = [0, 1, 2] as const;
const CAPACITY_GB = 64;
const SIGNALS = ["trace", "metrics", "logs"] as const;

export function SegmentedControlExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState<(typeof SIGNALS)[number]>("trace");
  const sizes = variant === views.sizes.id ? (["sm", "md"] as const) : (["md"] as const);
  return (
    <div {...stylex.props(styles.stack)}>
      {sizes.map((size) => (
        <SegmentedControl
          key={size}
          size={size}
          disabled={variant === views.disabled.id}
          aria-label={copy.diagnostics}
          value={value}
          onValueChange={(next) => {
            setValue(next);
            observe("valueChange", next);
          }}
          options={SIGNALS.map((signal, index) => ({
            value: signal,
            label: copy[signal],
            detail: variant === views.counts.id && <RecordMeta>{[8, 128, 0][index]}</RecordMeta>,
          }))}
        />
      ))}
    </div>
  );
}

export function ToggleButtonGroupExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState<string[]>(["trace", "logs"]);
  return (
    <ToggleButtonGroup
      multiple
      isDetached
      disabled={variant === views.disabled.id}
      aria-label={copy.diagnostics}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("valueChange", next.join(", "));
      }}
    >
      {SIGNALS.map((signal) => (
        <ToggleButton key={signal} value={signal}>
          {copy[signal]}
        </ToggleButton>
      ))}
    </ToggleButtonGroup>
  );
}

export function NumberFieldExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState<number | null>(3);
  return (
    <FormField
      label={copy.value}
      error={variant === views.invalid.id ? copy.outOfRange : undefined}
    >
      <NumberField
        value={value}
        min={1}
        max={12}
        locale={locale}
        decreaseLabel={copy.decrease}
        increaseLabel={copy.increase}
        disabled={variant === views.disabled.id}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
    </FormField>
  );
}

export function SliderExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(INITIAL_PROGRESS);
  return (
    <div {...stylex.props(styles.stack)}>
      <Slider
        aria-label={copy.volume}
        value={value}
        step={variant === views.stepped.id ? STEPPED_INCREMENT : 1}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
      <output {...stylex.props(styles.value)} aria-label={copy.value}>
        {value}
      </output>
    </div>
  );
}

export function ChipExample({ locale }: LabExampleProps) {
  const copy = foundationMessages[locale];
  return (
    <div {...stylex.props(styles.row)}>
      {foundationTones.map((tone) => (
        <Chip key={tone} color={tone}>
          {copy[tone]}
        </Chip>
      ))}
    </div>
  );
}

export function ProgressExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(INITIAL_PROGRESS);
  return (
    <div {...stylex.props(styles.stack)}>
      <Slider
        aria-label={copy.value}
        value={value}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      />
      {BAR_SIZES.map((size) => (
        <div key={size} {...stylex.props(styles.stack)}>
          <span {...stylex.props(styles.label)}>{size}</span>
          <ProgressBar label={copy.progress} size={size} value={value} locale={locale} />
        </div>
      ))}
    </div>
  );
}

export function CapacityButtonExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [used, setUsed] = useState(
    variant === views.zeroCapacity.id ? 0 : variant === views.fullCapacity.id ? CAPACITY_GB : 40,
  );
  return (
    <div {...stylex.props(styles.row)}>
      <Slider
        {...stylex.props(vocab.fill)}
        aria-label={copy.storage}
        max={CAPACITY_GB}
        value={used}
        onValueChange={(next) => {
          setUsed(next);
          observe("valueChange", next);
        }}
      />
      <CapacityButton
        label={copy.storage}
        value={used}
        max={CAPACITY_GB}
        locale={locale}
        formatDetail={(value, max) => `${value} / ${max} GB`}
      />
    </div>
  );
}

export function MeterExample({ locale }: LabExampleProps) {
  return (
    <div {...stylex.props(styles.stack)}>
      {BAR_SIZES.map((size) => (
        <div key={size} {...stylex.props(styles.stack)}>
          <span {...stylex.props(styles.label)}>{size}</span>
          {SHARES.map((used) => (
            <Meter
              key={used}
              label={foundationMessages[locale].storage}
              size={size}
              value={used}
              max={2}
              locale={locale}
            />
          ))}
        </div>
      ))}
    </div>
  );
}

export function StepsExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [current, setCurrent] = useState(1);
  const steps = [copy.stepRead, copy.stepFix, copy.stepProve];
  return (
    <div {...stylex.props(styles.stack)}>
      <Steps>
        {steps.map((step, index) => {
          const [status, label] =
            index < current
              ? (["completed", copy.stepDone] as const)
              : index > current
                ? (["pending", copy.stepPending] as const)
                : (["in_progress", copy.stepCurrent] as const);
          return (
            <Steps.Item key={step} status={status} label={label}>
              {step}
            </Steps.Item>
          );
        })}
      </Steps>
      <Button
        variant="outline"
        onClick={() => {
          const next = (current + 1) % (steps.length + 1);
          setCurrent(next);
          observe("change", next);
        }}
      >
        {copy.nextStep}
      </Button>
    </div>
  );
}

export function EmptyStateExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [created, setCreated] = useState(false);
  if (created)
    return (
      <div {...stylex.props(styles.stack)}>
        <p role="status">{copy.exampleAdded}</p>
        <Button
          variant="outline"
          onClick={() => {
            setCreated(false);
            observe("reset");
          }}
        >
          {copy.reset}
        </Button>
      </div>
    );
  return (
    <EmptyState
      icon={Bell}
      title={copy.nothingHere}
      sub={copy.emptyDescription}
      size={variant === views.compact.id ? "compact" : "comfortable"}
      action={
        <Button
          variant="primary"
          onClick={() => {
            setCreated(true);
            observe("create");
          }}
        >
          {copy.addExample}
        </Button>
      }
    />
  );
}
