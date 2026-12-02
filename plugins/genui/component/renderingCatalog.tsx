import * as token from "@flame/ui/tokens.stylex";
import ReactMarkdown from "react-markdown";
import {
  Fragment,
  createContext,
  useContext,
  useId,
  useState,
  useSyncExternalStore,
} from "react";
import {
  createComponentImplementation,
  type ReactCatalogComponent,
} from "@a2ui/react";
import { type ComponentApi, type ResolvedChildRef } from "@a2ui/web_core";
import { type Translate } from "@flame/component-sdk";
import {
  Button,
  Checkbox,
  FormField,
  Metadata,
  ModalDialog,
  RecordBody,
  RecordGroup,
  RecordHeading,
  Tabs,
  TextArea,
  TextField,
} from "@flame/ui";
import { createCatalog, trustedComponentApis } from "../contracts/catalog";
import { type InteractionController } from "./interactionController";
import { BarChart, DataTable, dataRecords } from "./dataViews";

export const CatalogDisplay = createContext<{
  controller: InteractionController;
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
        color: token.color.negative,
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

export const displayCatalog = createReactCatalog(trustedComponentApis, {
  text: ({ props }) => (
    <span
      dir="auto"
      style={{
        whiteSpace: "pre-wrap",
        overflowWrap: "anywhere",
        flexGrow: props.weight,
        fontSize: props.variant === "caption" ? token.fontSize.uiXs : undefined,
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
              borderInlineStart: `1px solid ${token.surface.divider}`,
              flexGrow: props.weight,
            }
          : {
              width: "100%",
              border: 0,
              borderBlockStart: `1px solid ${token.surface.divider}`,
              flexGrow: props.weight,
            }
      }
    />
  ),
  button: ({ props, buildChild }) => {
    const { controller } = useDisplay();
    return (
      <Button
        variant={
          props.variant === "primary"
            ? "primary"
            : props.variant === "borderless"
              ? "ghost"
              : "soft"
        }
        disabled={controller.blocked || props.isValid === false}
        style={{ flexGrow: props.weight }}
        onClick={() => {
          void props.action();
        }}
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
            <TextField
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
            label={text(props.label)}
            checked={props.value === true}
            onCheckedChange={props.setValue}
            invalid={props.isValid === false}
            aria-describedby={errors.length ? id : undefined}
          />
        </FormField>
        <FieldErrors id={id} errors={errors} />
      </div>
    );
  },
  tabs: ({ props, buildChild }) => {
    const [value, setValue] = useState<string | number>(0);
    const { t } = useDisplay();
    return (
      <Tabs
        ariaLabel={t("tabs.label")}
        value={value}
        onValueChange={setValue}
        items={props.tabs.map((tab, index) => ({
          value: index,
          label: text(tab.title),
          content: buildChild(tab.child),
        }))}
      />
    );
  },
  dialog: ({ props, buildChild }) => {
    const [open, setOpen] = useState(false);
    const { t } = useDisplay();
    return (
      <>
        <Button onClick={() => setOpen(true)}>{text(props.label)}</Button>
        <ModalDialog
          open={open}
          onOpenChange={setOpen}
          title={text(props.label)}
          closeLabel={t("dialog.close")}
        >
          {buildChild(props.child)}
        </ModalDialog>
      </>
    );
  },
  slider: ({ props }) => {
    const { t } = useDisplay();
    const id = useId();
    const min = props.min ?? 0;
    const value = props.value ?? min;
    const label = props.label === undefined ? t("slider.label") : text(props.label);
    return (
      <div style={{ ...fieldLayout, maxWidth: "24rem" }}>
        <FormField label={label}>
          <span
            style={{
              display: "grid",
              gridTemplateColumns: "minmax(0, 1fr) max-content",
              gap: token.space.s2,
              alignItems: "center",
            }}
          >
            <input
              type="range"
              min={min}
              max={props.max}
              step={props.steps ? (props.max - min) / props.steps : "any"}
              value={value}
              aria-invalid={props.isValid === false}
              aria-describedby={props.validationErrors?.length ? id : undefined}
              style={{ width: "100%", margin: 0, accentColor: token.color.accent }}
              onChange={(event) => props.setValue(event.currentTarget.valueAsNumber)}
            />
            <span aria-hidden="true" style={{ fontVariantNumeric: "tabular-nums" }}>
              {value}
            </span>
          </span>
        </FormField>
        <FieldErrors id={id} errors={props.validationErrors} />
      </div>
    );
  },
  dataTable: ({ props }) => {
    const { t } = useDisplay();
    return (
      <DataTable
        label={text(props.label)}
        columns={props.columns.map(({ field, label, kind }) => ({
          field,
          label: text(label),
          kind,
        }))}
        rows={dataRecords(props.rows)}
        empty={t("data.empty")}
        missing={t("data.missing")}
      />
    );
  },
  barChart: ({ props }) => {
    const { t } = useDisplay();
    return (
      <BarChart
        label={text(props.label)}
        categoryField={props.categoryField}
        valueField={props.valueField}
        rows={dataRecords(props.rows)}
        empty={t("data.empty")}
      />
    );
  },
  evidence: ({ props, buildChild }) => (
    <RecordGroup>
      {props.title !== undefined ? (
        <RecordHeading
          title={text(props.title)}
          description={props.location === undefined ? undefined : text(props.location)}
        />
      ) : props.location !== undefined ? (
        <Metadata>{text(props.location)}</Metadata>
      ) : null}
      {props.excerpt !== undefined && (
        <RecordBody as="blockquote">{text(props.excerpt)}</RecordBody>
      )}
      {props.child && buildChild(props.child)}
    </RecordGroup>
  ),
});
