import { useRef, useState } from "react";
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
  TransferProgress,
  RecordMeta,
  SegmentedControl,
  Slider,
  StepSummary,
  Steps,
  type StepItem,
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
          fullWidth={variant === views.fullWidth.id}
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

export function TransferProgressExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const total = 2_400_000;
  const staged = variant === views.stagedFile.id;
  const [received, setReceived] = useState(variant === views.lastByte.id ? total - 1 : 960_000);
  const [stopped, setStopped] = useState(staged);
  const advance = useRef<HTMLButtonElement>(null);
  const complete = received === total;
  return (
    <div {...stylex.props(styles.stack)}>
      <TransferProgress
        label={copy.fileTransfer}
        filename={staged ? undefined : copy.readerTitle + ".pdf"}
        received={received}
        total={total}
        locale={locale}
        formatAmount={({ received, total }) =>
          copy.transferAmount.replace("{received}", received).replace("{total}", total)
        }
        cancel={
          stopped || staged
            ? undefined
            : {
                label: copy.stopTransfer,
                finalFocus: advance,
                onClick() {
                  setStopped(true);
                  observe("stopped", received);
                },
              }
        }
      />
      <div {...stylex.props(styles.row)}>
        <Button
          ref={advance}
          size="sm"
          variant="tertiary"
          onClick={() => {
            const next = complete ? 0 : Math.min(total, received + 480_000);
            setReceived(next);
            setStopped(false);
            observe("received", next);
          }}
        >
          {complete ? copy.reset : stopped ? copy.resumeTransfer : copy.advanceTransfer}
        </Button>
      </div>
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

function ReportSteps({
  locale,
  variant,
  observe,
  summary,
}: LabExampleProps & { summary?: boolean }) {
  const copy = foundationMessages[locale];
  const long = variant === views.scrolling.id;
  const descriptions = [copy.stepRead, copy.stepFix, copy.stepProve];
  const [current, setCurrent] = useState(
    long ? 25 : variant === views.stepFinished.id ? descriptions.length : 1,
  );
  const month = new Intl.DateTimeFormat(locale, { month: "long", timeZone: "UTC" });
  const items: StepItem[] = Array.from({ length: long ? 36 : descriptions.length }, (_, i) => {
    const description = descriptions[i % descriptions.length]!;
    const active = i === current && !(variant === views.upcoming.id && current === 1);
    return {
      id: String(i),
      description: long
        ? month.format(Date.UTC(2026, Math.floor(i / descriptions.length), 1)) + " · " + description
        : description,
      status: i < current ? "completed" : active ? "in_progress" : "pending",
    };
  });
  const labels = {
    completed: copy.stepDone,
    in_progress: copy.stepCurrent,
    pending: copy.stepPending,
  };
  const statusLabel = (status: StepItem["status"]) => labels[status];
  return (
    <div {...stylex.props(styles.stack)}>
      {summary ? (
        <StepSummary
          items={items}
          labels={{
            title: copy.stepList,
            status: statusLabel,
            progress: (n, total) =>
              copy.stepPosition.replace("{n}", String(n)).replace("{total}", String(total)),
            complete: (done, total) =>
              copy.stepComplete.replace("{done}", String(done)).replace("{total}", String(total)),
          }}
          onOpenChange={(open) => observe("openChange", open)}
        />
      ) : (
        <Steps items={items} statusLabel={statusLabel} />
      )}
      <Button
        variant="outline"
        onClick={() => {
          const next = (current + 1) % (items.length + 1);
          setCurrent(next);
          observe("change", next);
        }}
      >
        {current === items.length ? copy.stepRestart : copy.nextStep}
      </Button>
    </div>
  );
}

export function StepSummaryExample(props: LabExampleProps) {
  return <ReportSteps {...props} summary />;
}

export function StepsExample(props: LabExampleProps) {
  return <ReportSteps {...props} />;
}

export function EmptyStateExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [created, setCreated] = useState(false);
  if (created) {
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
  }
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
