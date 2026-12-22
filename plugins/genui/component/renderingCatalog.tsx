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
import { DataBindingSchema } from "@a2ui/web_core/v1_0";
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
  EvidenceImage,
  Icon,
  imageSizeFromBase64,
  Label,
  Metadata,
  MetricValue,
  Modal,
  ProgressBar,
  RecordBody,
  RecordGroup,
  RecordHeading,
  Tabs,
  ToggleButton,
} from "@flame/ui";
import { createCatalog, trustedComponentApis } from "../contracts/catalog";
import { bindFields } from "../contracts/validation";
import { text, useDisplay, useInteractions, type Renderers } from "./display";
import { controls } from "./controls";
import {
  Chart,
  DataTable,
  RowResults,
  type ChartKind,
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

function DirectRows({
  data,
  path,
  options,
  render,
}: {
  data: A2uiContext["dataContext"];
  path: string;
  options: LinkedRows;
  render: RenderRows;
}) {
  // A nested draft write may mutate a record shared by two binding snapshots.
  // Read the collection signal so that nested writes still refresh every view.
  const resolved = data.resolvePath(path);
  const rows = useSignalValue(data.dataModel.getSignal(resolved));
  const [inspecting, inspect] = useState(false);
  const { t } = useDisplay();
  const binding = useInteractions(inspecting)?.sourceOf(resolved);
  return (
    <>
      <RowResults
        data={rows}
        options={options}
        render={render}
        indexLabel={inspecting ? t("data.index") : undefined}
      />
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
  { componentModel, dataContext }: A2uiContext,
  props: LinkedRows,
  render: RenderRows,
) {
  const selection = componentModel.properties.selected?.["@path"];
  const options = {
    ...props,
    selection:
      typeof selection === "string"
        ? dataContext.dataModel.getSignal(dataContext.resolvePath(selection))
        : undefined,
  };
  const binding = DataBindingSchema.safeParse(componentModel.properties.rows);
  if (binding.success) {
    const path = binding.data["@path"] ?? binding.data.path;
    if (path !== undefined) {
      return (
        <DirectRows
          data={dataContext}
          path={path}
          options={options}
          render={render}
        />
      );
    }
  }
  return <RowResults data={options.rows} options={options} render={render} />;
}

function chartRenderer(kind: ChartKind): Renderers["barChart"] {
  return function ChartView({ props, context }) {
    return displayRows(context, props, (view) => (
      <Chart
        {...view}
        kind={kind}
        label={text(props.label)}
        categoryField={props.categoryField}
        valueField={props.valueField}
        threshold={props.threshold}
      />
    ));
  };
}

export const displayCatalog = createReactCatalog(trustedComponentApis, {
  ...controls,
  grid: ({ props, buildChild }) => (
    <div
      style={{
        display: "grid",
        gridTemplateColumns: `repeat(auto-fit,minmax(min(100%,max(10rem,calc((100% - ${(props.columns ?? 2) - 1} * ${token.space.s3}) / ${props.columns ?? 2}))),1fr))`,
        gap: token.space.s3,
      }}
    >
      {children(props.children, buildChild)}
    </div>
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
  image: ({ props }) => {
    const { t } = useDisplay();
    const data =
      /^data:image\/(?:png|jpeg|webp);base64,([a-zA-Z0-9+/]+=*)$/.exec(
        props.url ?? "",
      );
    const size = data?.[1] && imageSizeFromBase64(data[1]);
    const alt = text(props.description ?? "");
    if (!size)
      return (
        <Metadata>
          {alt} · {t("image.unavailable")}
        </Metadata>
      );
    return (
      <EvidenceImage
        {...size}
        src={props.url}
        alt={alt}
        loading="lazy"
        decoding="async"
        labels={{
          view: t("image.view"),
          description: alt,
          close: t("dialog.close"),
          zoomIn: t("image.zoomIn"),
          zoomOut: t("image.zoomOut"),
          fit: t("image.fit"),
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
      {children(props.children, buildChild)}
    </ButtonGroup>
  ),
  metric: ({ props }) => (
    <div style={{ minWidth: 0, overflowWrap: "anywhere" }}>
      <Metadata>{text(props.label)}</Metadata>
      <MetricValue>
        {typeof props.value === "string" || typeof props.value === "number"
          ? String(props.value)
          : "—"}
        {props.unit && " " + text(props.unit)}
      </MetricValue>
    </div>
  ),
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

  barChart: chartRenderer("bar"),
  lineChart: chartRenderer("line"),
  sparkline: chartRenderer("sparkline"),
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
