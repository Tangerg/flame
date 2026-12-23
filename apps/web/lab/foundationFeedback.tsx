import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Bell } from "@flame/icons/react";
import {
  Button,
  EmptyState,
  Meter,
  NumberField,
  ProgressBar,
  SegmentedControl,
  Slider,
  Steps,
  Chip,
  ToggleButtonGroup,
  ToggleButton,
  Label,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import {
  foundationControlSizes,
  foundationTones,
  foundationViews as views,
} from "./foundationVariants";
import type { LabExampleProps } from "./story";

const INITIAL_PROGRESS = 40;
const STEPPED_INCREMENT = 10;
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
        >
          {SIGNALS.map((signal) => (
            <SegmentedControl.Item key={signal} value={signal}>
              {copy[signal]}
            </SegmentedControl.Item>
          ))}
        </SegmentedControl>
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
    <NumberField
      value={value}
      min={1}
      max={12}
      locale={locale}
      invalid={variant === views.invalid.id}
      disabled={variant === views.disabled.id}
      onValueChange={(next) => {
        setValue(next);
        observe("valueChange", next);
      }}
    >
      <Label>{copy.value}</Label>
      <NumberField.Group>
        <NumberField.DecrementButton aria-label={copy.decrease} />
        <NumberField.Input />
        <NumberField.IncrementButton aria-label={copy.increase} />
      </NumberField.Group>
    </NumberField>
  );
}

export function SliderExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState(INITIAL_PROGRESS);
  return (
    <div {...stylex.props(styles.stack)}>
      <Slider
        value={value}
        step={variant === views.stepped.id ? STEPPED_INCREMENT : 1}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      >
        <Slider.Track>
          <Slider.Fill />
          <Slider.Thumb aria-label={copy.volume} />
        </Slider.Track>
      </Slider>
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
        value={value}
        onValueChange={(next) => {
          setValue(next);
          observe("valueChange", next);
        }}
      >
        <Slider.Track>
          <Slider.Fill />
          <Slider.Thumb aria-label={copy.value} />
        </Slider.Track>
      </Slider>
      {foundationControlSizes.map((size) => (
        <div key={size} {...stylex.props(styles.stack)}>
          <span {...stylex.props(styles.label)}>{size}</span>
          <ProgressBar size={size} value={value} locale={locale}>
            <Label>{copy.progress}</Label>
            <ProgressBar.Output />
            <ProgressBar.Track>
              <ProgressBar.Fill />
            </ProgressBar.Track>
          </ProgressBar>
        </div>
      ))}
    </div>
  );
}

export function MeterExample({ locale }: LabExampleProps) {
  return (
    <div {...stylex.props(styles.stack)}>
      {foundationControlSizes.map((size, index) => (
        <Meter key={size} size={size} value={index} max={2} locale={locale}>
          <Label>{foundationMessages[locale].storage}</Label>
          <Meter.Output />
          <Meter.Track>
            <Meter.Fill />
          </Meter.Track>
        </Meter>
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
