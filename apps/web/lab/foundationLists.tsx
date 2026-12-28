import { Search } from "@flame/icons/react";
import {
  Button,
  FilterBar,
  ChoiceMenu,
  FilterMenu,
  ListRow,
  RecordGroup,
  RecordHeading,
  SearchList,
  SegmentedControl,
  Switch,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  viewport: { paddingBlockEnd: space.s2, paddingInline: space.s3 },
});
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
            <SegmentedControl aria-label={copy.formatTypes} value={scope} onValueChange={choose}>
              {options.map(({ value, label }) => (
                <SegmentedControl.Item value={value} key={value}>
                  {label}
                </SegmentedControl.Item>
              ))}
            </SegmentedControl>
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
