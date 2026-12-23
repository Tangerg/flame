import * as token from "@flame/ui/tokens.stylex";
import ReactMarkdown from "react-markdown";
import { createElement, Fragment, useLayoutEffect, useState } from "react";
import {
  createComponentImplementation,
  useSignalValue,
  useA2uiSurface,
  type ReactCatalogComponent,
} from "@a2ui/react";
import {
  type ComponentApi,
  type ComponentContext as A2uiContext,
  type ResolvedChildRef,
} from "@a2ui/web_core";
import { sourcePath, valueText } from "../contracts/records";
import { calculate } from "../contracts/quantities";
import { isDraftPath } from "../contracts/surfaceData";
import {
  ArrowLeft,
  ArrowRight,
  Calendar,
  Check,
  Heart,
  Home,
  Pencil,
  Plus,
  Refresh,
  Search,
  Star,
  Trash,
  X,
} from "@flame/icons/react";
import {
  Alert,
  Button,
  ButtonGroup,
  Chip,
  Disclosure,
  TextDiff,
  Facts,
  Icon,
  Label,
  Metadata,
  Modal,
  ProgressBar,
  RecordBody,
  RecordGroup,
  RecordHeading,
  Stats,
  Tabs,
  TileGrid,
  ToggleButton,
} from "@flame/ui";
import { createCatalog, trustedComponentApis } from "../contracts/catalog";
import { bindFields } from "../contracts/validation";
import { text, useDisplay, useInteractions, type Renderers } from "./display";
import { controls } from "./controls";
import { diagram } from "./diagram";
import { RecordPlot } from "./plot";
import { RecordedImage } from "./recordedImage";
import {
  DataTable,
  RowResults,
  type LinkedRows,
  type RowView,
} from "./dataViews";

const icons = {
  add: Plus,
  arrowBack: ArrowLeft,
  arrowForward: ArrowRight,
  calendarToday: Calendar,
  check: Check,
  close: X,
  delete: Trash,
  edit: Pencil,
  favorite: Heart,
  home: Home,
  refresh: Refresh,
  search: Search,
  star: Star,
};

// A2UI binds templates by position. When another record takes that
// position it must not inherit the old control's browser state or focus.
function DraftItem({
  path,
  children,
}: {
  path: string;
  children: React.ReactNode;
}) {
  const surface = useA2uiSurface();
  if (!surface) throw new Error("genui: missing list surface");
  const id = useSignalValue(surface.dataModel.getSignal(path + "/id"));
  return (
    <Fragment key={typeof id === "string" ? id : undefined}>
      {children}
    </Fragment>
  );
}

function useChildren(
  refs: readonly (string | ResolvedChildRef)[],
  build: (id: string, basePath?: string) => React.ReactNode,
) {
  const { keyedLists } = useDisplay();
  return refs.map((ref) => {
    if (typeof ref === "string")
      return <Fragment key={ref}>{build(ref)}</Fragment>;
    const key = JSON.stringify([ref.id, ref.basePath]);
    const child = build(ref.id, ref.basePath);
    const path = ref.basePath;
    return path && keyedLists?.has(path.slice(0, path.lastIndexOf("/"))) ? (
      <DraftItem key={key} path={path}>
        {child}
      </DraftItem>
    ) : (
      <Fragment key={key}>{child}</Fragment>
    );
  });
}
const inlineElements = ["p", "strong", "em", "code", "del", "br"];
function InlineParagraph({ children }: { children?: React.ReactNode }) {
  return <>{children}</>;
}
const inlineComponents = { p: InlineParagraph };
const tileInlineSize = "12em";
const justification = {
  start: "flex-start",
  end: "flex-end",
  center: "center",
  spaceAround: "space-around",
  spaceBetween: "space-between",
  spaceEvenly: "space-evenly",
  stretch: "stretch",
} as const;

function createReactCatalog<Components extends Record<string, ComponentApi>>(
  components: Components,
  renderers: Renderers<Components>,
) {
  const implementations: ReactCatalogComponent[] = [];
  for (const name in components) {
    const Render = renderers[name];
    const entry = createComponentImplementation(components[name], (options) => {
      const { props, context } = options;
      if (
        context.componentModel.properties.visible !== undefined &&
        (!("visible" in props) || props.visible !== true)
      )
        return null;
      return createElement(Render, options);
    });
    const View = entry.view;
    if (!View) throw new Error("genui: a resolved component view is required");
    implementations.push({
      ...entry,
      view(options) {
        const { node } = options;
        const surface = useA2uiSurface();
        useLayoutEffect(() => {
          if (surface && node.componentId === surface.rootId)
            return bindFields(surface.dataModel, node);
        }, [node, surface]);
        return <View {...options} />;
      },
    });
  }
  return createCatalog(implementations);
}

type RenderRows = (view: RowView) => React.ReactNode;

function SourcedRows({
  context,
  resolved,
  rows,
  children,
}: {
  context: A2uiContext;
  resolved: string;
  rows: unknown;
  children: (
    records: unknown,
    original?: ReadonlyMap<unknown, number>,
    indexLabel?: string,
  ) => React.ReactNode;
}) {
  const { dataContext, componentModel } = context;
  const source = useSignalValue(dataContext.dataModel.getSignal(resolved));
  const [inspecting, inspect] = useState(false);
  const { t } = useDisplay();
  const binding = useInteractions(inspecting)?.sourceOf(resolved);
  const expression = componentModel.properties.rows;
  const derived = expression?.["@call"] !== undefined;
  // React props contain copies. Resolve against the SDK's current records
  // for source identity and for in-place edits of nested draft fields.
  const records = !derived
    ? source
    : inspecting || isDraftPath(resolved)
      ? dataContext.resolveDynamicValue(expression)
      : rows;
  const original =
    inspecting && derived && Array.isArray(source)
      ? new Map(source.map((record, index) => [record, index]))
      : undefined;
  return (
    <>
      {children(records, original, inspecting ? t("data.index") : undefined)}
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
  { rows, selection }: LinkedRows,
  render: RenderRows,
) {
  const { dataContext, componentModel } = context;
  const { properties } = componentModel;
  const selected = properties.selection?.value?.["@path"];
  const signal =
    typeof selected === "string"
      ? dataContext.dataModel.getSignal(dataContext.resolvePath(selected))
      : undefined;
  const path = sourcePath(properties.rows);
  function show(
    data: unknown,
    original?: ReadonlyMap<unknown, number>,
    indexLabel?: string,
  ) {
    return (
      <RowResults
        data={data}
        selection={selection}
        signal={signal}
        original={original}
        indexLabel={indexLabel}
        render={render}
      />
    );
  }
  return path === undefined ? (
    show(rows)
  ) : (
    <SourcedRows
      context={context}
      resolved={dataContext.resolvePath(path)}
      rows={rows}
    >
      {show}
    </SourcedRows>
  );
}

export const displayCatalog = createReactCatalog(trustedComponentApis, {
  ...controls,
  grid: ({ props, buildChild }) => (
    <TileGrid
      style={{
        minWidth: 0,
        alignItems: "start",
        gridTemplateColumns: props.columns
          ? `repeat(auto-fit,minmax(min(100%,max(${tileInlineSize},calc((100% - ${props.columns - 1} * ${token.space.s3}) / ${props.columns}))),1fr))`
          : `repeat(auto-fit,minmax(min(100%,${tileInlineSize}),1fr))`,
        gap: token.space.s3,
      }}
    >
      {useChildren(props.children, buildChild)}
    </TileGrid>
  ),
  disclosure: ({ props, buildChild }) => (
    <Disclosure defaultOpen={props.expanded}>
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {text(props.label)}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content>
        <Disclosure.Body>{buildChild(props.child)}</Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  ),
  icon: ({ props }) => (
    <span
      role={props.label ? "img" : undefined}
      aria-label={props.label}
      aria-hidden={!props.label}
    >
      <Icon glyph={icons[props.name]} />
    </span>
  ),
  image: ({ props }) => (
    <RecordedImage source={props.source} description={props.description} />
  ),
  diagram,
  diff: ({ props }) => {
    const { t, locale } = useDisplay();
    if (typeof props.original !== "string" || typeof props.revised !== "string")
      return <Metadata>{t("data.missing")}</Metadata>;
    return (
      <TextDiff
        label={text(props.label)}
        original={props.original}
        revised={props.revised}
        language={props.language}
        locale={locale}
        labels={{
          changes: t("diff.changes"),
          original: t("diff.original"),
          revised: t("diff.revised"),
          copyOriginal: t("diff.copyOriginal"),
          copyRevised: t("diff.copyRevised"),
          copied: t("diff.copied"),
          unchanged: t("diff.unchanged"),
          tooLarge: t("diff.tooLarge"),
        }}
      />
    );
  },
  badge: ({ props }) => (
    <span>
      <Chip size="sm" variant="soft" color={props.tone}>
        {text(props.text)}
      </Chip>
    </span>
  ),
  banner: ({ props }) => (
    <Alert status={props.tone}>
      <Alert.Indicator />
      <Alert.Content>
        {props.title && <Alert.Title>{text(props.title)}</Alert.Title>}
        <Alert.Description>{text(props.text)}</Alert.Description>
      </Alert.Content>
    </Alert>
  ),
  buttonGroup: ({ props, buildChild }) => (
    <ButtonGroup
      role="group"
      aria-label={text(props.label)}
      style={{ flexWrap: "wrap" }}
    >
      {useChildren(props.children, buildChild)}
    </ButtonGroup>
  ),
  metric: ({ props }) => {
    const { locale, t } = useDisplay();
    const unit = props.unit ? " " + text(props.unit) : "";
    const change =
      props.baseline &&
      calculate("subtract", props.value, props.baseline.value);
    return (
      <div
        style={{
          minWidth: 0,
          overflowWrap: "anywhere",
          display: "grid",
          gap: token.space.s1,
        }}
      >
        <Stats
          values={[[text(props.label), (valueText(props.value) ?? "—") + unit]]}
          style={{
            paddingBlock: 0,
            // Stats uses inline-size containment. Give a wrapping Row a
            // preferred width for this metric even without a baseline.
            containIntrinsicInlineSize: tileInlineSize,
          }}
        />
        {props.baseline && (
          <Metadata>
            {text(props.baseline.label)} ·{" "}
            {change == null ? (
              t("data.missing")
            ) : (
              <bdi>
                {change.toLocaleString(locale, {
                  signDisplay: "exceptZero",
                  maximumSignificantDigits: 6,
                })}
                {unit}
              </bdi>
            )}
          </Metadata>
        )}
      </div>
    );
  },
  progressIndicator: ({ props }) => (
    <ProgressBar value={props.value ?? null} max={props.max ?? 100}>
      <Label>{text(props.label)}</Label>
      <ProgressBar.Output />
      <ProgressBar.Track>
        <ProgressBar.Fill />
      </ProgressBar.Track>
    </ProgressBar>
  ),
  // A binding may be waiting for a later statement or the first user action.
  text: ({ props }) =>
    props.text === undefined ? null : (
      <span
        dir="auto"
        style={{
          minWidth: 0,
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
        maxWidth: "100%",
        justifyContent: justification[props.justify ?? "start"],
        alignItems: props.align,
        gap: token.space.s3,
        minWidth: 0,
      }}
    >
      {useChildren(props.children, buildChild)}
    </div>
  ),
  column: ({ props, buildChild }) => (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        flexGrow: props.weight,
        maxWidth: "100%",
        justifyContent: justification[props.justify ?? "start"],
        alignItems: props.align,
        gap: token.space.s3,
        minWidth: 0,
      }}
    >
      {useChildren(props.children, buildChild)}
    </div>
  ),
  list: ({ props, buildChild }) => (
    <div
      style={{
        display: "flex",
        flexDirection: props.direction === "horizontal" ? "row" : "column",
        flexWrap: props.direction === "horizontal" ? "wrap" : undefined,
        flexGrow: props.weight,
        alignItems: props.align,
        gap: token.space.s2,
        minWidth: 0,
      }}
    >
      {useChildren(props.children, buildChild)}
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

  tabs: ({ props, buildChild }) => {
    const [value, setValue] = useState(0);
    const { t } = useDisplay();
    return (
      <Tabs
        style={{ flexGrow: props.weight }}
        value={value}
        onValueChange={setValue}
      >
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

  dataTable: ({ props, context }) => {
    return displayRows(context, props, (view) => (
      <DataTable
        {...view}
        label={text(props.label)}
        columns={props.columns.map(({ field, label, kind }) => ({
          field,
          label: text(label),
          kind,
        }))}
      />
    ));
  },

  plot: ({ props, context }) =>
    displayRows(context, props, (view) => (
      <RecordPlot
        {...view}
        label={text(props.label)}
        xField={props.xField}
        axis={props.axis}
        series={props.series.map((series) => ({
          kind: series.kind,
          field: series.field,
          endField: series.kind === "range" ? series.endField : undefined,
          label: text(series.label),
        }))}
        threshold={props.threshold}
        band={
          props.band && {
            from: props.band.from,
            to: props.band.to,
            label: text(props.band.label),
          }
        }
      />
    )),
  sparkline: ({ props, context }) =>
    displayRows(context, props, (view) => (
      <RecordPlot
        {...view}
        label={text(props.label)}
        xField={props.xField}
        series={[
          { kind: "line", label: props.valueField, field: props.valueField },
        ]}
        threshold={props.threshold}
        compact
      />
    )),
  facts: ({ props }) => (
    <Facts
      values={props.entries.map(({ label, value }) => [
        text(label),
        valueText(value) ?? "—",
      ])}
    />
  ),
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
