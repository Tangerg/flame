import * as token from "@flame/ui/tokens.stylex";
import ReactMarkdown from "react-markdown";
import {
  Fragment,
  createContext,
  useCallback,
  useContext,
  useId,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import {
  createComponentImplementation,
  useSignalValue,
  type ReactCatalogComponent,
} from "@a2ui/react";
import {
  type ComponentApi,
  type ComponentContext as A2uiContext,
  type ResolvedChildRef,
} from "@a2ui/web_core";
import { DataBindingSchema } from "@a2ui/web_core/v1_0";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Checkbox,
  FormField,
  FormGroup,
  isImeKey,
  Metadata,
  RecordBody,
  RecordGroup,
  RecordHeading,
  Tabs,
  ToggleButton,
  TextArea,
  Input,
  Modal,
  Label,
} from "@flame/ui";
import { createCatalog, trustedComponentApis } from "../contracts/catalog";
import { type InteractionController } from "./interactionController";
import { BarChart, DataTable, dataRecords } from "./dataViews";

export const CatalogDisplay = createContext<{
  controller: InteractionController;
  exactInputs: Set<HTMLInputElement>;
  t: Translate;
} | null>(null);
function useDisplay() {
  const value = useContext(CatalogDisplay);
  if (!value) throw new Error("genui: missing captured interface");
  useSyncExternalStore(
    value.controller.subscribe,
    value.controller.snapshot,
    value.controller.snapshot,
  );
  return value;
}
function text(value: unknown): string {
  if (typeof value !== "string")
    throw new Error("genui: expected a resolved string");
  return value;
}
function children(
  refs: readonly (string | ResolvedChildRef)[],
  build: (id: string, basePath?: string) => React.ReactNode,
) {
  return refs.map((ref) => (
    <Fragment
      key={
        typeof ref === "string" ? ref : JSON.stringify([ref.id, ref.basePath])
      }
    >
      {typeof ref === "string" ? build(ref) : build(ref.id, ref.basePath)}
    </Fragment>
  ));
}
const inlineElements = ["p", "strong", "em", "code", "del", "br"];
function InlineParagraph({ children }: { children?: React.ReactNode }) {
  return <>{children}</>;
}
const inlineComponents = { p: InlineParagraph };
const justification = {
  start: "flex-start",
  end: "flex-end",
  center: "center",
  spaceAround: "space-around",
  spaceBetween: "space-between",
  spaceEvenly: "space-evenly",
  stretch: "stretch",
} as const;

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

type ReactRenderers<Components extends Record<string, ComponentApi>> = {
  [Name in keyof Components]: Parameters<
    typeof createComponentImplementation<Components[Name]>
  >[1];
};

function createReactCatalog<Components extends Record<string, ComponentApi>>(
  components: Components,
  renderers: ReactRenderers<Components>,
) {
  const implementations: ReactCatalogComponent[] = [];
  for (const name in components) {
    implementations.push(
      createComponentImplementation(components[name], renderers[name]),
    );
  }
  return createCatalog(implementations);
}

type RenderRows = (
  rows: ReturnType<typeof dataRecords>,
  indexLabel?: string,
) => React.ReactNode;

function DirectRows({
  data,
  path,
  render,
}: {
  data: A2uiContext["dataContext"];
  path: string;
  render: RenderRows;
}) {
  // A nested draft write may mutate a record shared by two binding snapshots.
  // The data signal still publishes the collection change even when those snapshots compare equal.
  const signal = useMemo(
    () => data.resolveSignal({ "@path": path }),
    [data, path],
  );
  const rows = dataRecords(useSignalValue(signal));
  const [inspecting, inspect] = useState(false);
  const { controller, t } = useDisplay();
  const resolved = data.resolvePath(path);
  const binding = useMemo(
    () => (inspecting ? controller.sourceOf(resolved) : undefined),
    [controller, inspecting, resolved],
  );
  return (
    <>
      {render(rows, inspecting ? t("data.index") : undefined)}
      <ToggleButton
        size="sm"
        variant="ghost"
        pressed={inspecting}
        onPressedChange={inspect}
      >
        {t("data.source")}
      </ToggleButton>
      {inspecting && (
        <div style={{ overflowWrap: "anywhere" }}>
          <Metadata>
            <code>{resolved}</code>
          </Metadata>
          {binding && (
            <>
              <Metadata>
                {t("interaction.method")} · {binding.operation}
              </Metadata>
              <Metadata>
                {t("interaction.installation")} ·{" "}
                {binding.source.installationId} ·{" "}
                {binding.source.contributionId}
              </Metadata>
            </>
          )}
        </div>
      )}
    </>
  );
}

function displayRows(
  context: A2uiContext,
  resolved: unknown,
  render: RenderRows,
) {
  const binding = DataBindingSchema.safeParse(
    context.componentModel.properties.rows,
  );
  if (binding.success) {
    const path = binding.data["@path"] ?? binding.data.path;
    if (path !== undefined) {
      return (
        <DirectRows data={context.dataContext} path={path} render={render} />
      );
    }
  }
  return render(dataRecords(resolved));
}

export const displayCatalog = createReactCatalog(trustedComponentApis, {
  // A binding may be waiting for a later statement or the first user action.
  text: ({ props }) =>
    props.text === undefined ? null : (
      <span
        dir="auto"
        style={{
          whiteSpace: "pre-wrap",
          overflowWrap: "anywhere",
          flexGrow: props.weight,
          fontSize:
            props.variant === "caption" ? token.fontSize.uiXs : undefined,
        }}
      >
        <ReactMarkdown
          skipHtml
          unwrapDisallowed
          allowedElements={inlineElements}
          components={inlineComponents}
        >
          {text(props.text)}
        </ReactMarkdown>
      </span>
    ),
  row: ({ props, buildChild }) => (
    <div
      style={{
        display: "flex",
        flexWrap: "wrap",
        flexGrow: props.weight,
        justifyContent: justification[props.justify ?? "start"],
        alignItems: props.align,
        gap: token.space.s3,
        minWidth: 0,
      }}
    >
      {children(props.children, buildChild)}
    </div>
  ),
  column: ({ props, buildChild }) => (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        flexGrow: props.weight,
        justifyContent: justification[props.justify ?? "start"],
        alignItems: props.align,
        gap: token.space.s3,
        minWidth: 0,
      }}
    >
      {children(props.children, buildChild)}
    </div>
  ),
  list: ({ props, buildChild }) => (
    <div
      style={{
        display: "flex",
        flexDirection: props.direction === "horizontal" ? "row" : "column",
        flexGrow: props.weight,
        alignItems: props.align,
        gap: token.space.s2,
        minWidth: 0,
      }}
    >
      {children(props.children, buildChild)}
    </div>
  ),
  card: ({ props, buildChild }) => (
    <RecordGroup style={{ flexGrow: props.weight }}>
      {buildChild(props.child)}
    </RecordGroup>
  ),
  divider: ({ props }) => (
    <hr
      aria-orientation={props.axis ?? "horizontal"}
      style={
        props.axis === "vertical"
          ? {
              alignSelf: "stretch",
              height: "auto",
              border: 0,
              borderInlineStart: `1px solid ${token.surface.separator}`,
              flexGrow: props.weight,
            }
          : {
              width: "100%",
              border: 0,
              borderBlockStart: `1px solid ${token.surface.separator}`,
              flexGrow: props.weight,
            }
      }
    />
  ),
  button: ({ props, buildChild }) => {
    const { controller, exactInputs } = useDisplay();
    return (
      <Button
        disabled={controller.blocked || props.isValid === false}
        style={{ flexGrow: props.weight }}
        onClick={() => {
          for (const input of exactInputs) {
            if (
              !input.validity.valid &&
              input.getClientRects().length &&
              !input.closest("[inert], [aria-hidden=true]")
            ) {
              input.reportValidity();
              return;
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
      invalid: props.isValid === false,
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
  tabs: ({ props, buildChild }) => {
    const [value, setValue] = useState(0);
    const { t } = useDisplay();
    return (
      <Tabs value={value} onValueChange={setValue}>
        <Tabs.ListContainer>
          <Tabs.List aria-label={t("tabs.label")}>
            {props.tabs.map((tab, index) => (
              <Tabs.Tab key={index} value={index}>
                {text(tab.title)}
                <Tabs.Indicator />
              </Tabs.Tab>
            ))}
          </Tabs.List>
        </Tabs.ListContainer>
        {props.tabs.map((tab, index) => (
          <Tabs.Panel key={index} value={index}>
            {buildChild(tab.child)}
          </Tabs.Panel>
        ))}
      </Tabs>
    );
  },

  dialog: ({ props, buildChild }) => {
    const [open, setOpen] = useState(false);
    const { t } = useDisplay();
    return (
      <>
        <Button onClick={() => setOpen(true)} variant="ghost">
          {text(props.label)}
        </Button>
        <Modal open={open} onOpenChange={setOpen}>
          <Modal.Backdrop>
            <Modal.Container>
              <Modal.Dialog>
                <Modal.CloseTrigger aria-label={t("dialog.close")} />
                <Modal.Header>
                  <Modal.Heading>{text(props.label)}</Modal.Heading>
                </Modal.Header>
                <Modal.Body>{buildChild(props.child)}</Modal.Body>
              </Modal.Dialog>
            </Modal.Container>
          </Modal.Backdrop>
        </Modal>
      </>
    );
  },
  slider: ({ props }) => {
    const { exactInputs, t } = useDisplay();
    const id = useId();
    const min = props.min ?? 0;
    const value = props.value ?? min;
    const step = props.steps ? (props.max - min) / props.steps : "any";
    const label =
      props.label === undefined ? t("slider.label") : text(props.label);
    const [edit, setEdit] = useState<{
      text: string;
      error?: "range" | "step";
    }>();
    const register = useCallback(
      (input: HTMLInputElement | null) => {
        if (!input) return;
        exactInputs.add(input);
        return () => {
          exactInputs.delete(input);
        };
      },
      [exactInputs],
    );
    const apply = (input: HTMLInputElement) => {
      if (!input.validity.valid || !Number.isFinite(input.valueAsNumber))
        return false;
      props.setValue(input.valueAsNumber);
      setEdit(undefined);
      return true;
    };
    const issue = (input: HTMLInputElement) =>
      input.validity.stepMismatch ? "step" : "range";
    const revealError = (input: HTMLInputElement) => {
      if (!input.validity.valid)
        setEdit({ text: input.value, error: issue(input) });
    };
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
            <input
              type="range"
              aria-label={label}
              min={min}
              max={props.max}
              step={step}
              value={value}
              aria-invalid={invalid || undefined}
              aria-describedby={errors.length ? id : undefined}
              style={{
                width: "100%",
                margin: 0,
                accentColor: token.color.accent,
              }}
              onChange={(event) => apply(event.currentTarget)}
            />
            <Input
              ref={register}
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
                const text = input.value;
                const error = issue(input);
                setEdit((previous) => ({
                  text,
                  error: previous?.error && error,
                }));
              }}
              onBlur={(event) => revealError(event.currentTarget)}
              onInvalid={(event) => revealError(event.currentTarget)}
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
  dataTable: ({ props, context }) => {
    const { t } = useDisplay();
    return displayRows(context, props.rows, (rows, indexLabel) => (
      <DataTable
        label={text(props.label)}
        columns={props.columns.map(({ field, label, kind }) => ({
          field,
          label: text(label),
          kind,
        }))}
        rows={rows}
        indexLabel={indexLabel}
        empty={t("data.empty")}
        missing={t("data.missing")}
      />
    ));
  },
  barChart: ({ props, context }) => {
    const { t } = useDisplay();
    return displayRows(context, props.rows, (rows, indexLabel) => (
      <BarChart
        label={text(props.label)}
        categoryField={props.categoryField}
        valueField={props.valueField}
        rows={rows}
        indexLabel={indexLabel}
        empty={t("data.empty")}
      />
    ));
  },
  evidence: ({ props, buildChild }) => {
    const location =
      props.location === undefined ? undefined : text(props.location);
    return (
      <RecordGroup>
        {props.title !== undefined ? (
          <RecordHeading title={text(props.title)} description={location} />
        ) : location !== undefined ? (
          <Metadata>{location}</Metadata>
        ) : null}
        {props.excerpt !== undefined && (
          <RecordBody as="blockquote">{text(props.excerpt)}</RecordBody>
        )}
        {props.child && buildChild(props.child)}
      </RecordGroup>
    );
  },
});
