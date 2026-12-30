import * as token from "@flame/ui/tokens.stylex";
import { createElement, Fragment, useLayoutEffect } from "react";
import {
  createComponentImplementation,
  useSignalValue,
  useA2uiSurface,
  type ReactCatalogComponent,
} from "@a2ui/react";
import {
  Catalog,
  type ComponentApi,
  type ResolvedChildRef,
} from "@a2ui/web_core";
import projection from "./catalog.generated.json" with { type: "json" };
import { operationResultPath } from "../contracts/surfaceData";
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
  Notice,
  Button,
  Card,
  Chip,
  Disclosure,
  TextDiff,
  Icon,
  InlineMarkdown,
  Metadata,
  ContentDialog,
  Readout,
  RecordBody,
  RecordGroup,
  RecordHeading,
  ContentTabs,
  TileGrid,
  Separator,
} from "@flame/ui";
import {
  A2UI_VERSION,
  CATALOG_ID,
  catalogFunctions,
  fieldValueSchemas,
  trustedComponentApis,
  type Pending,
} from "../contracts/catalog";
import { bindFields } from "../contracts/form";
import { genuiTiming } from "../contracts/timing";
import { text, useDisplay, usePreference, type Renderers } from "./display";
import { PendingView, ReadingBoundary } from "./presentation";
import { controls } from "./controls";
import { readings } from "./readings";
import { diagram } from "./diagram";
import { RecordPlot } from "./plot";
import { RecordedImage } from "./recordedImage";
import { DataTable, displayRows } from "./dataViews";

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
  const { bindings } = useDisplay();
  return refs.map((ref) => {
    if (typeof ref === "string") {
      return <Fragment key={ref}>{build(ref)}</Fragment>;
    }
    const key = JSON.stringify([ref.id, ref.basePath]);
    const child = build(ref.id, ref.basePath);
    const path = ref.basePath;
    return path &&
      bindings?.keyedLists.has(path.slice(0, path.lastIndexOf("/"))) ? (
      <DraftItem key={key} path={path}>
        {child}
      </DraftItem>
    ) : (
      <Fragment key={key}>{child}</Fragment>
    );
  });
}
const spacing = {
  none: "0px",
  tight: token.space.s1,
  normal: token.space.s3,
  loose: token.space.s5,
};
const justification = {
  start: "flex-start",
  end: "flex-end",
  center: "center",
  spaceAround: "space-around",
  spaceBetween: "space-between",
  spaceEvenly: "space-evenly",
  stretch: "stretch",
} as const;

function createReactComponents<
  Components extends Record<
    string,
    ComponentApi & { pending?: Pending | "button" }
  >,
>(components: Components, renderers: Renderers<Components>) {
  const implementations: ReactCatalogComponent[] = [];
  for (const name in components) {
    const Render = renderers[name];
    const { pending } = components[name];
    const entry = createComponentImplementation(components[name], (options) => {
      const { props, context } = options;
      const { bindings, readOnly, t } = useDisplay();
      const { properties } = context.componentModel;
      if (
        properties.visible !== undefined &&
        (!("visible" in props) || props.visible !== true)
      ) {
        return null;
      }
      // A2UI can omit an unresolved binding or resolve it to null when
      // an edit clears an operand. Neither supplies a message to display.
      if (
        properties.text !== undefined &&
        (!("text" in props) || props.text == null)
      ) {
        return null;
      }
      if (
        pending &&
        pending !== "button" &&
        !bindings?.isReady(context.componentModel.id, context.dataContext.path)
      ) {
        return readOnly ? null : <PendingView kind={pending} values={props} />;
      }
      const disabled =
        readOnly &&
        (pending === "button" ||
          fieldValueSchemas.has(context.componentModel.type));
      return (
        <ReadingBoundary value={props} fallback={t("data.unavailable")}>
          {createElement(
            Render,
            disabled
              ? { ...options, props: { ...props, disabled: true } }
              : options,
          )}
        </ReadingBoundary>
      );
    });
    const View = entry.view;
    if (!View) throw new Error("genui: a resolved component view is required");
    implementations.push({
      ...entry,
      view(options) {
        const { node } = options;
        const surface = useA2uiSurface();
        useLayoutEffect(() => {
          if (surface && node.componentId === surface.rootId) {
            return bindFields(surface.dataModel, node);
          }
        }, [node, surface]);
        return <View {...options} />;
      },
    });
  }
  return implementations;
}

// The SDK walks every schema for both child slots and the Express document.
// Only function implementations vary by locale. Decode the generated
// document once per installed module and give each SDK caller a fresh copy.
const documentTiming = genuiTiming();
const serializedCatalog = await new Response(
  new Blob([
    Uint8Array.from(atob(projection.deflatedDocument), (c) => c.charCodeAt(0)),
  ])
    .stream()
    .pipeThrough(new DecompressionStream("deflate")),
).text();
documentTiming?.("document");

const childReferences: Catalog<ReactCatalogComponent>["componentRefMap"] =
  Object.fromEntries(
    Object.entries(projection.children).map(
      ([type, { singleRefs, listRefs, nestedRefs }]) => [
        type,
        {
          singleRefs: new Set<string>(singleRefs),
          listRefs: new Set<string>(listRefs),
          nestedRefs: Object.fromEntries(
            Object.entries<string[]>(nestedRefs).map(([name, refs]) => [
              name,
              new Set(refs),
            ]),
          ),
        },
      ],
    ),
  );

/** Per-locale React catalog backed by the generated SDK document and child references. */
export class DisplayCatalog extends Catalog<ReactCatalogComponent> {
  constructor(locale: string) {
    super(CATALOG_ID, A2UI_VERSION, components, catalogFunctions(locale));
  }

  override toJson(): Record<string, unknown> {
    return JSON.parse(serializedCatalog);
  }

  override get componentRefMap() {
    return childReferences;
  }
}

const components = createReactComponents(trustedComponentApis, {
  ...controls,
  ...readings,
  grid: ({ props, buildChild }) => (
    <TileGrid
      fit={{
        minWidth: Readout.tileWidth,
        maxColumns: props.columns,
        gap: spacing[props.gap ?? "normal"],
      }}
      style={{ alignItems: "start" }}
    >
      {useChildren(props.children, buildChild)}
    </TileGrid>
  ),
  disclosure: ({ props, buildChild, context }) => {
    const [expanded, change] = usePreference(
      context,
      "expanded",
      !!props.expanded,
    );
    return (
      <Disclosure
        summary={text(props.label)}
        open={expanded}
        onOpenChange={change}
      >
        {buildChild(props.child)}
      </Disclosure>
    );
  },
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
    if (
      typeof props.original !== "string" ||
      typeof props.revised !== "string"
    ) {
      return <Metadata>{t("data.missing")}</Metadata>;
    }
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
          copied: t("common.copied"),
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
    <Notice status={props.tone} title={props.title && text(props.title)}>
      {text(props.text)}
    </Notice>
  ),
  buttonGroup: ({ props, buildChild }) => (
    <div
      role="group"
      aria-label={text(props.label)}
      style={{
        display: "flex",
        flexWrap: "wrap",
        alignItems: "start",
        justifyContent: "start",
        gap: token.space.s1,
        minWidth: 0,
      }}
    >
      {useChildren(props.children, buildChild)}
    </div>
  ),
  text: ({ props }) => (
    <span
      dir="auto"
      style={{
        minWidth: 0,
        whiteSpace: "pre-wrap",
        overflowWrap: "anywhere",
        flexGrow: props.weight,
        fontSize: props.variant === "caption" ? token.fontSize.uiSm : undefined,
        color: props.variant === "caption" ? token.color.muted : undefined,
      }}
    >
      <InlineMarkdown>{text(props.text)}</InlineMarkdown>
    </span>
  ),
  row: ({ props, buildChild, context }) => {
    const { bindings, readOnly } = useDisplay();
    const { surface, path } = context.dataContext;
    const graph = surface?.componentsModel;
    let minHeight: string | undefined;
    // A compact editor may arrive first in every repeated row. A late
    // labeled field would move the focused control once for each earlier row.
    if (graph && path !== "/" && bindings && !bindings.closed && !readOnly) {
      const children = graph.getChildIds(context.componentModel.id);
      if (
        children.some((id) => !graph.has(id)) &&
        children.some((id) => {
          const child = graph.get(id);
          return (
            child &&
            fieldValueSchemas.has(child.type) &&
            bindings.isReady(id, path)
          );
        })
      ) {
        minHeight = token.layout.labeledFieldHeight;
      }
    }
    return (
      <div
        style={{
          display: "flex",
          flexWrap: "wrap",
          flexGrow: props.weight,
          maxWidth: "100%",
          justifyContent: justification[props.justify ?? "start"],
          alignItems: props.align,
          gap: spacing[props.gap ?? "normal"],
          minHeight,
          minWidth: 0,
        }}
      >
        {useChildren(props.children, buildChild)}
      </div>
    );
  },
  column: ({ props, buildChild }) => (
    <div
      style={{
        display: "flex",
        flexDirection: "column",
        flexGrow: props.weight,
        maxWidth: "100%",
        justifyContent: justification[props.justify ?? "start"],
        alignItems: props.align,
        gap: spacing[props.gap ?? "normal"],
        minWidth: 0,
      }}
    >
      {useChildren(props.children, buildChild)}
    </div>
  ),
  list: ({ props, buildChild }) => (
    <div
      tabIndex={-1}
      style={{
        display: "flex",
        flexDirection: props.direction === "horizontal" ? "row" : "column",
        flexWrap: props.direction === "horizontal" ? "wrap" : undefined,
        flexGrow: props.weight,
        alignItems: props.align,
        maxWidth: "100%",
        gap: token.space.s3,
        minWidth: 0,
      }}
    >
      {useChildren(props.children, buildChild)}
    </div>
  ),
  card: ({ props, buildChild }) => (
    <Card
      variant="secondary"
      style={{ minWidth: 0, maxWidth: "100%", flexGrow: props.weight }}
    >
      <Card.Content>{buildChild(props.child)}</Card.Content>
    </Card>
  ),
  divider: ({ props }) => (
    <Separator orientation={props.axis} style={{ flexGrow: props.weight }} />
  ),

  tabs: ({ props, context, buildChild }) => {
    const [value, setValue] = usePreference(context, "tab", 0);
    const { t, bindings, readOnly } = useDisplay();
    const declared = context.componentModel.properties.tabs;
    const items = props.tabs.map((tab, index) => ({
      value: index,
      label: text(tab.title),
      disabled: !bindings?.isReady(
        declared[index].child,
        context.dataContext.path,
      ),
      content: buildChild(tab.child),
    }));
    // Keep the active editor when a preceding tab arrives late.
    const firstReady =
      !readOnly && !bindings?.closed && items[value]?.disabled
        ? items.find((item) => !item.disabled)?.value
        : undefined;
    useLayoutEffect(() => {
      if (firstReady !== undefined) setValue(firstReady);
    }, [firstReady, setValue]);
    return (
      <ContentTabs
        label={t("tabs.label")}
        style={{ flexGrow: props.weight }}
        value={value}
        onValueChange={setValue}
        pending={!readOnly && <PendingView kind="section" values={props} />}
        items={items}
      />
    );
  },

  operationResult: ({ props, context, buildChild }) => {
    const model = context.dataContext.dataModel;
    const status = useSignalValue(
      model.getSignal(operationResultPath(props.actionId) + "/status"),
    );
    // The operation controller publishes a replacement on every attempt.
    // Don't offer an action on the previous response while refreshing.
    return status === "success" ? <>{buildChild(props.child)}</> : null;
  },
  dialog: ({ props, buildChild }) => {
    const { t } = useDisplay();
    const title = text(props.label);
    return (
      <ContentDialog
        title={title}
        trigger={<Button variant="ghost">{title}</Button>}
        closeLabel={t("common.close")}
        isDismissable
      >
        {buildChild(props.child)}
      </ContentDialog>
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
          isRowHeader: kind === "rowHeader",
          numeric: kind && kind === "quantity",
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
        xLabel={props.xLabel && text(props.xLabel)}
        tableLabel={props.tableLabel && text(props.tableLabel)}
        referenceX={props.referenceX}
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
  evidence: ({ props, buildChild }) => {
    const location = props.location == null ? undefined : text(props.location);
    return (
      <RecordGroup>
        {props.title != null ? (
          <RecordHeading title={text(props.title)} description={location} />
        ) : location !== undefined ? (
          <Metadata>{location}</Metadata>
        ) : null}
        {props.excerpt != null && (
          <RecordBody as="blockquote">{text(props.excerpt)}</RecordBody>
        )}
        {props.child && buildChild(props.child)}
      </RecordGroup>
    );
  },
});
