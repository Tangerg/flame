import { iconGlyph } from "@/ui/icons/index";
import { Activity, Suspense, useRef, useState, type ReactNode } from "react";
import { flushSync } from "react-dom";
import * as stylex from "@stylexjs/stylex";
import { color, space, surface, type as typeStep } from "@flame/ui/tokens.stylex";
import { ChoiceList, ChoiceOption } from "@/ui/index";
import { Chip as ReferenceChip } from "@/ui/index";
import { TranscriptMark } from "@/ui/index";
import { FilePath } from "@/ui/index";
import { Gauge } from "@/ui/index";
import { Kbd } from "@/ui/index";
import { Loader } from "@/ui/index";
import { SectionLabel } from "@/ui/index";
import {
  Slider,
  Switch,
  Input,
  vocab,
  Alert,
  Chip,
  ListBox,
  Label,
  Tooltip,
  ToggleButtonGroup,
  ToggleButton,
  ProgressBar,
} from "@flame/ui";
import { SelectTrigger } from "@/ui/index";
import { SkeletonList } from "@/ui/index";
import { StatusDot } from "@/ui/index";
import { StepMark } from "@/ui/index";
import { TextButton } from "@/ui/index";
import { Well } from "@/ui/index";
import {
  Panel,
  PanelHeader,
  FilterBar,
  FormField,
  FormRow,
  ListRow,
  Metadata,
  Select,
  Badge,
  Button,
  Checkbox,
  Dropdown,
  EmptyState,
  SearchField,
  TextArea,
  TextField,
  Toolbar,
  DiffStat,
  Popover,
} from "@flame/ui";
import { Icon } from "@/ui/icons/index";
const styles = stylex.create({
  page: {
    display: "grid",
    gridTemplateColumns: "repeat(auto-fill, minmax(320px, 1fr))",
    alignContent: "start",
    gap: space.s6,
    height: "100vh",
    overflowY: "auto",
    padding: space.s6,
    backgroundColor: surface.canvas,
    color: color.foreground,
  },
  specimen: { display: "flex", flexDirection: "column", gap: space.s2, minWidth: 0 },
  name: { color: color.foregroundFaint },
  row: { display: "flex", flexWrap: "wrap", alignItems: "center", gap: space.s2 },
  column: { display: "flex", flexDirection: "column", gap: space.s2 },
  fill: { width: "100%" },
});

function Specimen({ name, children }: { name: string; children: ReactNode }) {
  return (
    <section data-atom={name} {...stylex.props(styles.specimen)}>
      <div {...stylex.props(styles.name, typeStep.uiXs)}>{name}</div>
      {children}
    </section>
  );
}

const noop = () => {};

const BUTTON_VARIANTS = [
  { variant: "primary", label: "Primary" },
  { variant: "secondary", label: "Secondary" },
  { variant: "tertiary", label: "Tertiary" },
  { variant: "outline", label: "Outline" },
  { variant: "ghost", label: "Ghost" },
  { variant: "danger", label: "Delete" },
  { variant: "danger-soft", label: "Remove" },
] as const;

function ToggleButtonGroupSpecimen() {
  const [value, setValue] = useState("trace");
  return (
    <ToggleButtonGroup
      aria-label="Diagnostics"
      disallowEmptySelection
      value={[value]}
      onValueChange={([next]) => next !== undefined && setValue(next)}
    >
      <ToggleButton value="trace">Trace</ToggleButton>
      <ToggleButton value="metrics">Metrics</ToggleButton>
      <ToggleButton value="logs">Logs</ToggleButton>
    </ToggleButtonGroup>
  );
}

function ChoiceSpecimen({ multiple }: { multiple: boolean }) {
  const values = ["alpha", "beta", "gamma"] as const;
  const [value, setValue] = useState<string[]>(["beta"]);
  return (
    <ChoiceList
      multiple={multiple}
      value={value}
      values={values}
      labelledBy="atoms-choice"
      numbered={!multiple}
      onValueChange={setValue}
    >
      {values.map((option, index) => (
        <ChoiceOption
          key={option}
          multiple={multiple}
          value={option}
          selected={value.includes(option)}
          ordinal={index + 1}
          label={option}
        >
          {option}
        </ChoiceOption>
      ))}
    </ChoiceList>
  );
}

export function VisualAtomsFixture({ state }: { state: string | null }) {
  switch (state) {
    case "input-contracts":
      return <VisualInputContractFixture />;
    case "popup-retirement":
      return <VisualPopupRetirementFixture lifetime="Activity" />;
    case "popup-retirement-suspense":
      return <VisualPopupRetirementFixture lifetime="Suspense" />;
    case "popup-close-unmount":
      return <VisualSynchronousCloseFixture />;
    case "popup-opening-activity":
      return <VisualOpeningCallbackFixture lifetime="Activity" />;
    case "popup-opening-suspense":
      return <VisualOpeningCallbackFixture lifetime="Suspense" />;
    default:
      return <AtomsGallery />;
  }
}

function AtomsGallery() {
  const [status, setStatus] = useState("pending");
  const [search, setSearch] = useState("");
  return (
    <main data-slot="atoms-gallery" {...stylex.props(styles.page)}>
      <Specimen name="shared-panel">
        <Panel
          label="Shared Memory controls"
          header={
            <PanelHeader
              title="Agent memory"
              description="Facts and preferences for future work."
            />
          }
          controls={
            <FilterBar
              label="Memory controls"
              search={
                <SearchField value={search}>
                  <SearchField.Group>
                    <SearchField.SearchIcon />
                    <SearchField.Input
                      onChange={(event) => setSearch(event.target.value)}
                      aria-label="Search memory"
                      placeholder="Recorded text or ID"
                    />
                  </SearchField.Group>
                </SearchField>
              }
              actions={
                <Toolbar label="Memory actions">
                  <Tooltip>
                    <Button
                      aria-label="Refresh"
                      onClick={noop}
                      variant="ghost"
                      isIconOnly
                      size="md"
                    >
                      <Icon name="loop" size="md" />
                    </Button>
                    <Tooltip.Content>Refresh</Tooltip.Content>
                  </Tooltip>
                  <Button variant="primary" size="lg" onClick={noop}>
                    <Icon name="plus" size="sm" /> Add memory
                  </Button>
                </Toolbar>
              }
            >
              <Select
                value={status}
                onValueChange={(value) => value !== null && setStatus(value)}
                items={[
                  { value: "pending", label: "Pending review" },
                  { value: "active", label: "Active" },
                ]}
              >
                <Select.Trigger aria-label="Memory status">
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
            </FilterBar>
          }
        >
          <ListRow>
            <p>Keep the durable fact with its owner.</p>
            <Metadata>Project · User authored · Pinned</Metadata>
          </ListRow>
        </Panel>
      </Specimen>
      <Specimen name="form-alignment">
        <FormRow>
          <FormField label="Short label">
            <Input aria-label="Short form value" defaultValue="One line" />
          </FormField>
          <FormField label="A longer translated field label that wraps onto several lines">
            <Input aria-label="Long form value" defaultValue="One line" />
          </FormField>
        </FormRow>
      </Specimen>
      <Specimen name="button">
        <div {...stylex.props(styles.column)}>
          {BUTTON_VARIANTS.map(({ variant, label }) => (
            <div key={variant} {...stylex.props(styles.row)}>
              <Button variant={variant}>{label}</Button>
              <Button disabled variant={variant}>
                {label} disabled
              </Button>
              <Button variant={variant} isPending>
                {label} pending
              </Button>
            </div>
          ))}
        </div>
      </Specimen>
      <Specimen name="unavailable-controls">
        <TextButton disabled shape="row">
          Disabled text action
        </TextButton>
        <TextButton isPending shape="row">
          Pending text action
        </TextButton>
        <ToggleButtonGroup
          disabled
          aria-label="Unavailable diagnostics"
          disallowEmptySelection
          value={["trace"]}
          onValueChange={noop}
        >
          <ToggleButton value="trace">Trace</ToggleButton>
          <ToggleButton value="metrics">Metrics</ToggleButton>
        </ToggleButtonGroup>
        <span id="atoms-disabled-choice">Unavailable choices</span>
        <ChoiceList
          disabled
          multiple={false}
          value={[]}
          values={["unavailable"]}
          labelledBy="atoms-disabled-choice"
          onValueChange={noop}
        >
          <ChoiceOption
            disabled
            multiple={false}
            value="unavailable"
            selected={false}
            label="Unavailable choice"
          >
            Unavailable choice
          </ChoiceOption>
        </ChoiceList>
      </Specimen>
      <Specimen name="icon-only-button">
        <div {...stylex.props(styles.row)}>
          <Tooltip>
            <Button aria-label="Search" variant="ghost" isIconOnly size="sm">
              <Icon name="search" size="xs" />
            </Button>
            <Tooltip.Content>Search</Tooltip.Content>
          </Tooltip>
          <Tooltip>
            <Button aria-label="Copy" variant="ghost" isIconOnly size="sm">
              <Icon name="copy" size="sm" />
            </Button>
            <Tooltip.Content>Copy</Tooltip.Content>
          </Tooltip>
          <Tooltip>
            <Button aria-label="Settings" variant="ghost" isIconOnly size="md">
              <Icon name="settings" size="md" />
            </Button>
            <Tooltip.Content>Settings</Tooltip.Content>
          </Tooltip>
          <Tooltip>
            <Button aria-label="Notifications" variant="ghost" isIconOnly size="md">
              <Icon name="bell" size="md" />
              <Badge color="accent" variant="primary" size="sm" placement="top-right">
                3
              </Badge>
            </Button>
            <Tooltip.Content>Notifications</Tooltip.Content>
          </Tooltip>
          <Tooltip>
            <Button disabled aria-label="Delete" variant="ghost" isIconOnly size="sm">
              <Icon name="trash" size="sm" />
            </Button>
            <Tooltip.Content>Delete</Tooltip.Content>
          </Tooltip>
        </div>
      </Specimen>
      <Specimen name="text-button">
        <div {...stylex.props(styles.row)}>
          <TextButton tone="muted">Muted</TextButton>
          <TextButton tone="faint">Faint</TextButton>
          <TextButton tone="accent">Accent</TextButton>
          <TextButton tone="danger">Danger</TextButton>
        </div>
      </Specimen>
      <Specimen name="switch">
        <div {...stylex.props(styles.row)}>
          <Switch checked={false} onCheckedChange={noop}>
            <Switch.Content aria-label="Off">
              <Switch.Control>
                <Switch.Thumb />
              </Switch.Control>
            </Switch.Content>
          </Switch>
          <Switch checked onCheckedChange={noop}>
            <Switch.Content aria-label="On">
              <Switch.Control>
                <Switch.Thumb />
              </Switch.Control>
            </Switch.Content>
          </Switch>
          <Switch checked={false} disabled onCheckedChange={noop}>
            <Switch.Content aria-label="Off disabled">
              <Switch.Control>
                <Switch.Thumb />
              </Switch.Control>
            </Switch.Content>
          </Switch>
          <Switch checked disabled onCheckedChange={noop}>
            <Switch.Content aria-label="On disabled">
              <Switch.Control>
                <Switch.Thumb />
              </Switch.Control>
            </Switch.Content>
          </Switch>
        </div>
      </Specimen>
      <Specimen name="checkbox">
        <div {...stylex.props(styles.column)}>
          <Checkbox checked={false} onCheckedChange={noop}>
            <Checkbox.Content>
              <Checkbox.Control>
                <Checkbox.Indicator />
              </Checkbox.Control>
              <Label>Unchecked</Label>
            </Checkbox.Content>
          </Checkbox>
          <Checkbox checked onCheckedChange={noop}>
            <Checkbox.Content>
              <Checkbox.Control>
                <Checkbox.Indicator />
              </Checkbox.Control>
              <Label>Checked</Label>
            </Checkbox.Content>
          </Checkbox>
          <Checkbox checked={false} disabled onCheckedChange={noop}>
            <Checkbox.Content>
              <Checkbox.Control>
                <Checkbox.Indicator />
              </Checkbox.Control>
              <Label>Disabled</Label>
            </Checkbox.Content>
          </Checkbox>
        </div>
      </Specimen>
      <Specimen name="toggle-button-group">
        <ToggleButtonGroupSpecimen />
      </Specimen>
      <Specimen name="slider">
        <Slider value={40} onValueChange={noop}>
          <Slider.Track>
            <Slider.Fill />
            <Slider.Thumb aria-label="Volume" />
          </Slider.Track>
        </Slider>
      </Specimen>
      <Specimen name="choice-list-single">
        <span id="atoms-choice" hidden>
          Choice
        </span>
        <ChoiceSpecimen multiple={false} />
      </Specimen>
      <Specimen name="choice-list-multiple">
        <ChoiceSpecimen multiple />
      </Specimen>
      <Specimen name="text-field">
        <div {...stylex.props(styles.column)}>
          <Input placeholder="Placeholder" aria-label="Empty" />
          <Input defaultValue="Filled value" aria-label="Filled" />
          <Input
            defaultValue="Invalid value"
            aria-label="Invalid"
            aria-invalid={true || undefined}
          />
          <Input defaultValue="Disabled" disabled aria-label="Disabled" />
          <SearchField value={search}>
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Search…"
                aria-label="Search"
              />
            </SearchField.Group>
          </SearchField>
          <TextArea placeholder="Write a note" aria-label="Note" />
        </div>
      </Specimen>
      <Specimen name="select-trigger">
        <SelectTrigger
          label="gpt-5 · high"
          purpose="Model"
          leading={<Icon name="sparkle" size="sm" />}
        />
        <SelectTrigger label="Disabled selection" purpose="Model" disabled />
        <SelectTrigger label="Pending selection" purpose="Model" isPending />
        <Select
          disabled
          value="pending"
          onValueChange={noop}
          items={[{ value: "pending", label: "Pending review" }]}
        >
          <Select.Trigger aria-label="Disabled status">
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
      </Specimen>
      <Specimen name="dropdown">
        <Dropdown>
          <Button variant="secondary">Record actions</Button>
          <Dropdown.Popover placement="bottom start" aria-label="Record actions">
            <Dropdown.Menu>
              <Dropdown.Item onClick={noop}>Open record</Dropdown.Item>
              <Dropdown.Item onClick={noop}>Edit record</Dropdown.Item>
              <Dropdown.Item variant="danger" disabled onClick={noop}>
                Delete record
              </Dropdown.Item>
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      </Specimen>
      <Specimen name="chip">
        <div {...stylex.props(styles.row)}>
          <Chip>Default</Chip>
          <Chip color="accent">Accent</Chip>
          <Chip color="success">Success</Chip>
          <Chip color="warning">Warning</Chip>
          <Chip color="danger">Danger</Chip>
        </div>
      </Specimen>
      <Specimen name="reference-chip-kbd">
        <div {...stylex.props(styles.row)}>
          <ReferenceChip icon="file" onClose={noop} closeLabel="Remove">
            main.go
          </ReferenceChip>
          <ReferenceChip kind="attached" icon="image">
            screenshot.png
          </ReferenceChip>
          <Kbd>⌘</Kbd>
          <Kbd>K</Kbd>
        </div>
      </Specimen>
      <Specimen name="status">
        <div {...stylex.props(styles.row)}>
          <StatusDot tone="idle" />
          <StatusDot tone="running" />
          <StatusDot tone="waiting" />
          <StatusDot tone="ok" />
          <StatusDot tone="err" />
          <Gauge value={0.62} label="Context" />
          <DiffStat added={12} removed={4} />
        </div>
      </Specimen>
      <Specimen name="diff-stat">
        <DiffStat added={12} removed={4} />
        <DiffStat added={0} removed={0} />
        <DiffStat added={0} removed={undefined} />
        <DiffStat added={undefined} removed={undefined} />
        <DiffStat added={1234567} removed={7654321} />
      </Specimen>
      <Specimen name="progress">
        <div {...stylex.props(styles.column, styles.fill)}>
          <ProgressBar value={40} aria-label="Bar">
            <ProgressBar.Track>
              <ProgressBar.Fill />
            </ProgressBar.Track>
          </ProgressBar>
          <ProgressBar value={70} aria-label="Row" size="sm">
            <ProgressBar.Track>
              <ProgressBar.Fill />
            </ProgressBar.Track>
          </ProgressBar>
          <Loader text="Loading" />
        </div>
      </Specimen>
      <Specimen name="steps">
        <div {...stylex.props(styles.column)}>
          <StepMark state="done" label="Completed" />
          <StepMark state="active" label="In progress" />
          <StepMark state="pending" label="Pending" />
        </div>
      </Specimen>
      <Specimen name="system-message">
        <div {...stylex.props(styles.column)}>
          <Alert status="default">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>Information message.</Alert.Description>
            </Alert.Content>
          </Alert>
          <Alert status="success">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>Saved.</Alert.Description>
            </Alert.Content>
          </Alert>
          <Alert status="warning">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>Check this first.</Alert.Description>
            </Alert.Content>
          </Alert>
          <Alert status="danger">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>Something failed.</Alert.Description>
            </Alert.Content>
          </Alert>
          <Alert status="warning">
            <Alert.Indicator />
            <Alert.Content>
              <Alert.Description>
                {`The original command remains unresolved.\n${"installation_digest_".repeat(12)}`}
              </Alert.Description>
            </Alert.Content>
            <Button size="sm" variant="tertiary">
              {"Review installation details and retry the original operation"}
            </Button>
          </Alert>
        </div>
      </Specimen>
      <Specimen name="section-mark">
        <div {...stylex.props(styles.column)}>
          <SectionLabel trailing="3">Section</SectionLabel>
          <TranscriptMark>Today</TranscriptMark>
          <TranscriptMark intent="accent" icon={<Icon name="check" size="xs" />}>
            Approved
          </TranscriptMark>
        </div>
      </Specimen>
      <Specimen name="well-path">
        <div {...stylex.props(styles.column)}>
          <Well>go test ./...</Well>
          <FilePath path="apps/web/src/ui/atoms/switch.tsx" />
          <Button size="sm" variant="ghost">
            Before long JSON
          </Button>
          <Well cap="md" wrap="pre">
            {JSON.stringify(
              { content: "A recorded tool result retains its original content. ".repeat(8) },
              null,
              2,
            )}
          </Well>
        </div>
      </Specimen>
      <Specimen name="empty-skeleton">
        <div {...stylex.props(styles.column)}>
          <EmptyState
            icon={iconGlyph("bell")}
            title="Nothing here"
            sub="New items appear here."
            size="compact"
          />
          <SkeletonList count={2} label="Loading" />
        </div>
      </Specimen>
    </main>
  );
}

const noteStyle = { maxHeight: 160 };

const pendingPopupOwner = new Promise<never>(() => {});

function PendingPopupOwner(): never {
  throw pendingPopupOwner;
}

function VisualPopupRetirementFixture({ lifetime }: { lifetime: "Activity" | "Suspense" }) {
  const [visible, setVisible] = useState(true);
  const [open, setOpen] = useState(false);
  const popups = (
    <section aria-label="Popup owner" {...stylex.props(styles.column)}>
      <Popover open={open} onOpenChange={(next) => setOpen(next)}>
        <Popover.Trigger>Controlled popup</Popover.Trigger>
        <Popover.Content aria-label="Controlled panel">
          <Popover.Dialog>
            <Input aria-label="Controlled value" />
            <Button onClick={() => setVisible(false)} variant="ghost">
              Hide popup owner
            </Button>
          </Popover.Dialog>
        </Popover.Content>
      </Popover>
      <Popover>
        <Popover.Trigger>Uncontrolled popup</Popover.Trigger>
        <Popover.Content aria-label="Uncontrolled panel">
          <Popover.Dialog>
            <Input aria-label="Uncontrolled value" />
            <Button onClick={() => setVisible(false)} variant="ghost">
              Hide popup owner
            </Button>
          </Popover.Dialog>
        </Popover.Content>
      </Popover>
    </section>
  );
  return (
    <main {...stylex.props(styles.page)}>
      <Specimen name="popup-retirement">
        <Button onClick={() => setVisible(true)} variant="ghost">
          Show popup owner
        </Button>
        {lifetime === "Activity" ? (
          <Activity mode={visible ? "visible" : "hidden"}>{popups}</Activity>
        ) : (
          <Suspense fallback={<p>Waiting for popup owner</p>}>
            {!visible && <PendingPopupOwner />}
            {popups}
          </Suspense>
        )}
      </Specimen>
    </main>
  );
}

function VisualSynchronousCloseFixture() {
  const [mounted, setMounted] = useState(true);
  const [open, setOpen] = useState(false);
  const [closes, setCloses] = useState(0);
  const restore = useRef<HTMLButtonElement>(null);
  return (
    <main {...stylex.props(styles.page)}>
      <Specimen name="popup-close-unmount">
        <Button ref={restore} onClick={() => setMounted(true)} variant="ghost">
          Restore owner
        </Button>
        <output aria-label="Close deliveries">{closes}</output>
        {mounted && (
          <Popover
            open={open}
            onOpenChange={(next) => {
              if (next) setOpen(true);
              else {
                flushSync(() => {
                  setOpen(false);
                  setCloses((count) => count + 1);
                  setMounted(false);
                });
                restore.current?.focus();
              }
            }}
          >
            <Popover.Trigger>Popup to retire</Popover.Trigger>
            <Popover.Content aria-label="Callback panel">
              <Popover.Dialog>
                <Input aria-label="Callback value" />
              </Popover.Dialog>
            </Popover.Content>
          </Popover>
        )}
      </Specimen>
    </main>
  );
}

function VisualOpeningCallbackFixture({ lifetime }: { lifetime: "Activity" | "Suspense" }) {
  const [visible, setVisible] = useState(true);
  const retireNext = useRef(true);
  const restore = useRef<HTMLButtonElement>(null);
  const popup = (
    <Popover
      onOpenChange={(next) => {
        if (next && retireNext.current) {
          retireNext.current = false;
          flushSync(() => setVisible(false));
          restore.current?.focus();
          flushSync(() => setVisible(true));
        }
      }}
    >
      <Popover.Trigger>Popup to retire</Popover.Trigger>
      <Popover.Content aria-label="Callback panel">
        <Popover.Dialog>
          <Input aria-label="Callback value" />
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
  return (
    <main {...stylex.props(styles.page)}>
      <Specimen name="popup-opening">
        <Button ref={restore} onClick={() => setVisible(true)} variant="ghost">
          Restore owner
        </Button>
        {lifetime === "Activity" ? (
          <Activity mode={visible ? "visible" : "hidden"}>{popup}</Activity>
        ) : (
          <Suspense fallback={<p>Waiting for popup owner</p>}>
            {!visible && <PendingPopupOwner />}
            {popup}
          </Suspense>
        )}
      </Specimen>
    </main>
  );
}

function VisualInputContractFixture() {
  const initial = "A short note";
  const [value, setValue] = useState(initial);
  const [search, setSearch] = useState("match");
  const [visible, setVisible] = useState(false);
  const [narrow, setNarrow] = useState(false);
  const [fontSize, setFontSize] = useState(14);
  const [longHint, setLongHint] = useState(false);
  const [pending, setPending] = useState(true);
  const [submitted, setSubmitted] = useState(0);
  return (
    <main {...stylex.props(styles.page)}>
      <section
        {...stylex.props(styles.column)}
        style={{ width: narrow ? 180 : 440, maxWidth: "100%" }}
      >
        <Button variant="outline" onClick={() => setVisible(!visible)}>
          {visible ? "Hide notes" : "Show notes"}
        </Button>
        <Button variant="outline" onClick={() => setNarrow(!narrow)}>
          Toggle note width
        </Button>
        <Button
          variant="outline"
          onClick={() => setFontSize((current) => (current === 14 ? 24 : 14))}
        >
          Toggle note font
        </Button>
        <Button variant="outline" onClick={() => setLongHint(!longHint)}>
          Toggle note hint
        </Button>
        <form onReset={() => setValue(initial)}>
          <div hidden={!visible}>
            <TextArea
              rows={1}
              aria-label="Controlled note"
              value={value}
              placeholder={longHint ? "Compare the recorded observation." : "Note"}
              onChange={(event) => setValue(event.target.value)}
              style={{ maxHeight: 160, fontSize }}
              {...stylex.props(vocab.autosize)}
            />
            <TextArea
              rows={1}
              aria-label="Uncontrolled note"
              defaultValue={initial}
              placeholder={longHint ? "Compare the recorded observation." : "Note"}
              style={noteStyle}
              {...stylex.props(vocab.autosize)}
            />
          </div>
          <Button variant="outline" type="reset">
            Reset notes
          </Button>
        </form>
        <SearchField value={search} onClear={() => setSearch("")}>
          <SearchField.Group>
            <SearchField.SearchIcon />
            <SearchField.Input
              onChange={(event) => setSearch(event.target.value)}
              aria-label="Editable search"
            />
            <SearchField.ClearButton aria-label="Clear editable search" />
          </SearchField.Group>
        </SearchField>
        {(["disabled", "readOnly", "pending"] as const).map((state) => (
          <SearchField
            value="fixed"
            onClear={() => {
              throw new Error("Immutable search cleared");
            }}
          >
            <SearchField.Group>
              <SearchField.SearchIcon />
              <SearchField.Input
                key={state}
                {...{ [state]: true }}
                aria-label={`${state} search`}
              />
              <SearchField.ClearButton aria-label={`Clear ${state} search`} />
            </SearchField.Group>
          </SearchField>
        ))}
      </section>
      <section {...stylex.props(styles.column)}>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            setSubmitted((count) => count + 1);
          }}
        >
          <FormField label="Submission note">
            <Input defaultValue="Keep this draft" />
          </FormField>
          <Button type="submit" variant="ghost" isPending={pending}>
            Save submission note
          </Button>
        </form>
        <Button onClick={() => setPending(!pending)} variant="ghost">
          {pending ? "Finish pending submission" : "Mark submission pending"}
        </Button>
        <p role="status">Submissions: {submitted}</p>
        <ToggleButtonGroupSpecimen />
        {(["boxed", "bare", "inline", "well"] as const).map((variant) => (
          <FormField key={variant} label={`${variant} invalid note`}>
            <TextArea
              defaultValue="Keep the validation mark while focused"
              aria-invalid={true || undefined}
            />
          </FormField>
        ))}
      </section>
    </main>
  );
}
