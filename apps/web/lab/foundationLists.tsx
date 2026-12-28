import { Bell, FileSpreadsheet, FileText, Search } from "@flame/icons/react";
import {
  Button,
  FilterBar,
  ChoiceMenu,
  FilterMenu,
  Icon,
  InlineAutocomplete,
  InlineLiteral,
  ListRow,
  Metadata,
  RecordGroup,
  RecordHeading,
  SearchList,
  SegmentedControl,
  Switch,
  Tile,
  TileGrid,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  lookup: { display: "flex", flexDirection: "column", minWidth: 0, height: "min(20rem, 80dvh)" },
  viewport: { paddingBlockEnd: space.s2, paddingInline: space.s3 },
});

export function TileGridExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const paired = variant === views.twoColumns.id;
  const icons = [
    { name: "FileText", label: copy.note, glyph: FileText },
    { name: "Bell", label: copy.notifications, glyph: Bell },
    { name: "Search", label: copy.search, glyph: Search },
  ];
  if (paired) icons.push({ name: "FileSpreadsheet", label: copy.file, glyph: FileSpreadsheet });
  return (
    <TileGrid
      aria-label={copy.iconSamples}
      fit={paired ? { minWidth: "12em", maxColumns: 2 } : undefined}
    >
      {icons.map(({ name, label, glyph }) => (
        <Tile
          key={name}
          visual={<Icon glyph={glyph} size={24} />}
          unframed={variant === views.unframed.id}
        >
          <strong>{label}</strong>
          <Metadata>
            <InlineLiteral>{name}</InlineLiteral>
          </Metadata>
        </Tile>
      ))}
    </TileGrid>
  );
}

const formats = [
  ...["DOCX", "EPUB", "HTML", "Markdown", "ODT", "PDF", "TXT"].map((name) => ({
    name,
    kind: "documents",
  })),
  ...["GIF", "JPEG", "PNG", "SVG", "WebP"].map((name) => ({ name, kind: "images" })),
];
const frequent = ["DOCX", "Markdown", "PDF", "JPEG", "PNG"];
function useFormats({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [scope, setScope] = useState(variant === views.filtered.id ? "images" : "all");
  const [common, setCommon] = useState(variant === views.filtered.id);
  const [query, setQuery] = useState(variant === views.noMatches.id ? "HEIC" : "");
  const options = [
    { value: "all", label: copy.allTypes },
    { value: "documents", label: copy.documentType },
    { value: "images", label: copy.imageType },
  ];
  const search = {
    label: copy.searchFormat,
    clearLabel: copy.clear,
    value: query,
    onValueChange(next: string) {
      setQuery(next);
      observe("queryChange.length", next.length);
    },
  };
  const match = query.trim().toLowerCase();
  const names = formats
    .filter(
      ({ name, kind }) =>
        (scope === "all" || scope === kind) &&
        (!common || frequent.includes(name)) &&
        name.toLowerCase().includes(match),
    )
    .map(({ name }) => name);
  function choose(next: string) {
    setScope(next);
    observe("scope", next);
  }
  function toggle(next: boolean) {
    setCommon(next);
    observe("frequent", next);
  }
  return { copy, scope, common, options, search, names, choose, toggle };
}

function Filters({ model }: { model: ReturnType<typeof useFormats> }) {
  const { copy, scope, options, choose, common, toggle } = model;
  const count = Number(scope !== "all") + Number(common);
  return (
    <FilterMenu
      label={count ? copy.filterFormats + " (" + count + ")" : copy.filterFormats}
      isActive={count > 0}
    >
      <ChoiceMenu.Group
        label={copy.formatTypes}
        value={scope}
        options={options}
        onValueChange={choose}
      />
      <FilterMenu.Toggle isOn={common} onChange={toggle}>
        {copy.frequent}
      </FilterMenu.Toggle>
    </FilterMenu>
  );
}

function Formats({ names, empty }: { names: string[]; empty: string }) {
  if (!names.length) return <span role="status">{empty}</span>;
  return (
    <RecordGroup variant="list">
      {names.map((name) => (
        <ListRow key={name}>
          <RecordHeading title={name} />
        </ListRow>
      ))}
    </RecordGroup>
  );
}

export function FilterMenuExample(props: LabExampleProps) {
  const model = useFormats(props);
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <div {...stylex.props(foundationStyles.row)}>
        <Filters model={model} />
      </div>
      <Formats names={model.names} empty={model.copy.noFormat} />
    </div>
  );
}

export function FilterBarExample(props: LabExampleProps) {
  const model = useFormats(props);
  const { copy, scope, options, choose, common, toggle, search, names } = model;
  const compact = props.variant === views.compact.id;
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <FilterBar
        label={copy.formatLabel}
        lists={
          !compact && (
            <SegmentedControl
              aria-label={copy.formatTypes}
              value={scope}
              onValueChange={choose}
              options={options}
            />
          )
        }
        search={search}
        actions={compact && <Filters model={model} />}
      >
        {!compact && (
          <Switch checked={common} onCheckedChange={toggle}>
            {copy.frequent}
          </Switch>
        )}
      </FilterBar>
      <Formats names={names} empty={copy.noFormat} />
    </div>
  );
}

export function InlineAutocompleteExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [current, setCurrent] = useState("PDF");
  const [value, setValue] = useState(
    variant === views.noMatches.id ? "HEIC" : variant === views.filtered.id ? "p" : "",
  );
  const query = value.trim().toLowerCase();
  const results =
    !query && variant === views.filtered.id
      ? undefined
      : formats
          .filter(({ name }) => name.toLowerCase().includes(query))
          .map(({ name, kind }) => ({
            id: name,
            label: name,
            context: kind === "images" ? copy.imageType : copy.documentType,
          }));
  return (
    <div {...stylex.props(styles.lookup)}>
      <InlineAutocomplete
        variant={variant === views.compact.id ? "compact" : "navigation"}
        label={copy.formatLabel}
        search={{
          label: copy.searchFormat,
          clearLabel: copy.clear,
          value,
          onValueChange: (next) => {
            setValue(next);
            observe("queryChange.length", next.length);
          },
        }}
        currentId={current}
        results={results}
        empty={copy.noFormat}
        onSelect={({ id }) => {
          setCurrent(id);
          observe("select", id);
        }}
      >
        <Formats names={frequent} empty={copy.noFormat} />
      </InlineAutocomplete>
    </div>
  );
}

export function SearchListExample(props: LabExampleProps) {
  const { copy, search, names } = useFormats(props);
  const [selected, setSelected] = useState(frequent);
  return (
    <div {...stylex.props(foundationStyles.scroll, styles.viewport)}>
      <SearchList
        label={copy.formatLabel}
        search={search}
        actions={
          <Button
            variant="ghost"
            onClick={() => {
              setSelected(frequent);
              props.observe("reset");
            }}
          >
            {copy.restoreFormats}
          </Button>
        }
        empty={!names.length && { icon: Search, title: copy.noFormat }}
      >
        {!!names.length && (
          <RecordGroup variant="list">
            {names.map((name) => (
              <ListRow key={name}>
                <Switch
                  checked={selected.includes(name)}
                  onCheckedChange={(checked) => {
                    setSelected((current) =>
                      checked ? [...current, name] : current.filter((item) => item !== name),
                    );
                    props.observe(name, checked);
                  }}
                >
                  {name}
                </Switch>
              </ListRow>
            ))}
          </RecordGroup>
        )}
      </SearchList>
    </div>
  );
}
