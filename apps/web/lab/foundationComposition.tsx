import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  Checkbox,
  Facts,
  FieldList,
  FilterBar,
  Form,
  FormActions,
  FormField,
  FormGroup,
  FormRow,
  FormSection,
  ListRow,
  Metadata,
  Panel,
  PanelHeader,
  PanelHost,
  RecordBody,
  RecordEntry,
  RecordGroup,
  RecordHeading,
  RevisionChoice,
  type RevisionSide,
  TextArea,
  Chip,
  Input,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function PanelExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [search, setSearch] = useState("");
  const notes = [
    { title: copy.bankBirds, text: copy.birdsNote, draft: true },
    { title: copy.bankPier, text: copy.pierNote },
    { title: copy.bankFerry, text: copy.ferryNote },
  ].filter(({ title }) =>
    title.toLocaleLowerCase(locale).includes(search.toLocaleLowerCase(locale)),
  );
  const change = (next: string) => {
    setSearch(next);
    observe("queryChange.length", next.length);
  };
  const panel = (
    <Panel
      label={copy.library}
      header={<PanelHeader title={copy.library} description={copy.libraryDescription} />}
      controls={
        <FilterBar
          label={copy.filters}
          search={{
            label: copy.search,
            placeholder: copy.searchPlaceholder,
            clearLabel: copy.clear,
            value: search,
            onValueChange: change,
          }}
        />
      }
    >
      <RecordGroup variant="list">
        {notes.map(({ title, text, draft }) => (
          <ListRow key={title}>
            <RecordHeading title={title} status={draft && <Chip>{copy.local}</Chip>} />
            <Metadata>{text}</Metadata>
          </ListRow>
        ))}
      </RecordGroup>
      {!notes.length && <p role="status">{copy.noMatches}</p>}
    </Panel>
  );
  return (
    <div {...stylex.props(styles.scroll)}>
      {variant === views.standalone.id ? (
        panel
      ) : (
        <PanelHost density={variant === views.compact.id ? "compact" : "page"}>{panel}</PanelHost>
      )}
    </div>
  );
}

export function FormExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const nameInput = useRef<HTMLInputElement>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState(copy.draft);
  const [reviewed, setReviewed] = useState(false);
  const [submitted, setSubmitted] = useState(false);
  const [saved, setSaved] = useState(false);
  const nameValid = name.trim().length > 0;
  const invalid = !nameValid && (submitted || variant === views.invalid.id);
  return (
    <Form
      onSubmit={(event) => {
        event.preventDefault();
        setSubmitted(true);
        setSaved(nameValid);
        if (!nameValid) {
          nameInput.current?.focus({ preventScroll: true });
          nameInput.current?.labels?.[0]?.scrollIntoView({ block: "center", inline: "nearest" });
        }
        observe(nameValid ? "submit.length" : "validation", nameValid ? name.length : "name");
      }}
    >
      <FormSection title={copy.formTitle}>
        <FormRow>
          <FormField
            label={copy.name}
            hint={copy.nameHint}
            error={invalid ? copy.invalid : undefined}
          >
            <Input
              ref={nameInput}
              value={name}
              onChange={(event) => {
                setName(event.target.value);
                setSaved(false);
                observe("nameChange.length", event.target.value.length);
              }}
            />
          </FormField>
          <FormGroup label={copy.review}>
            <Checkbox
              checked={reviewed}
              onCheckedChange={(next) => {
                setReviewed(next);
                setSaved(false);
                observe("reviewedChange", next);
              }}
              className={stylex.props(styles.fieldChoice).className}
            >
              {copy.accept}
            </Checkbox>
          </FormGroup>
        </FormRow>
        <FormField label={copy.description}>
          <TextArea
            rows={3}
            value={description}
            onChange={(event) => {
              setDescription(event.target.value);
              setSaved(false);
              observe("descriptionChange.length", event.target.value.length);
            }}
          />
        </FormField>
      </FormSection>
      <FormActions
        label={copy.formActions}
        feedback={saved ? <p role="status">{copy.saved}</p> : undefined}
      >
        <Button
          type="button"
          onClick={() => {
            setName("");
            setDescription(copy.draft);
            setReviewed(false);
            setSubmitted(false);
            setSaved(false);
            observe("reset");
          }}
          variant="ghost"
        >
          {copy.reset}
        </Button>
        <Button variant="primary" type="submit">
          {copy.save}
        </Button>
      </FormActions>
    </Form>
  );
}

export function FieldListExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const disabled = variant === views.disabled.id;
  const pairs = variant === views.pairs.id;
  const annotated = variant === views.annotated.id;
  const nextId = useRef(3);
  const [stops, setStops] = useState(() =>
    [
      { id: 1, name: copy.flowDock, time: "08:20", note: copy.flowDockNote },
      { id: 2, name: copy.flowLake, time: "09:15", note: copy.flowLakeNote },
    ].slice(0, variant === views.empty.id ? 0 : annotated ? 1 : 2),
  );
  return (
    <FormGroup label={copy.tripStops}>
      <FieldList
        rows={stops}
        paired={pairs}
        rowKey={(row) => row.id}
        disabled={disabled}
        maxRows={annotated ? 2 : undefined}
        addLabel={copy.stopAdd}
        removeLabel={(position) => copy.stopRemove.replace("{position}", String(position))}
        createRow={() => ({ id: nextId.current++, name: "", time: "", note: "" })}
        onRowsChange={(next) => {
          setStops(next);
          observe("stops", next.length);
        }}
      >
        {(row, update) => {
          const place = (
            <Input
              aria-label={annotated ? undefined : copy.stopName}
              placeholder={annotated ? undefined : copy.stopName}
              disabled={disabled}
              readOnly={pairs && row.id === 1}
              value={row.name}
              onChange={(event) => update({ ...row, name: event.target.value })}
            />
          );
          const time = (
            <Input
              aria-label={annotated ? undefined : copy.time}
              placeholder={annotated ? undefined : copy.time}
              disabled={disabled}
              value={row.time}
              onChange={(event) => update({ ...row, time: event.target.value })}
            />
          );
          if (pairs) {
            return (
              <>
                {place}
                {time}
              </>
            );
          }
          if (!annotated) return place;
          return (
            <>
              <FormRow>
                <FormField label={copy.stopName}>{place}</FormField>
                <FormField label={copy.time}>{time}</FormField>
              </FormRow>
              <FormField label={copy.stopNote}>
                <TextArea
                  value={row.note}
                  onChange={(event) => update({ ...row, note: event.target.value })}
                />
              </FormField>
            </>
          );
        }}
      </FieldList>
    </FormGroup>
  );
}

export function RevisionChoiceExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [side, setSide] = useState<RevisionSide>("mine");
  return (
    <RevisionChoice
      label={copy.keepVersion}
      mine={{ label: copy.mine, text: copy.revisedSentence }}
      theirs={{ label: copy.theirs, text: copy.originalSentence }}
      value={side}
      disabled={variant === views.disabled.id}
      onValueChange={(next) => {
        setSide(next);
        observe("version", next);
      }}
    />
  );
}

export function RecordsExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [selected, setSelected] = useState<number | null>(null);
  const notes = [
    { title: copy.bankBirds, text: copy.birdsNote, ready: true },
    { title: copy.bankPier, text: copy.pierNote },
    { title: copy.bankFerry, text: copy.ferryNote },
  ];
  const opened = selected === null ? undefined : notes[selected];
  return (
    <div {...stylex.props(styles.stack)}>
      <RecordGroup variant={variant === views.cards.id ? "cards" : "list"}>
        {notes.map(({ title, text, ready }, index) => (
          <ListRow key={index} variant={variant === views.cards.id ? "card" : "row"}>
            <RecordEntry
              aria-current={selected === index ? "true" : undefined}
              onOpen={() => {
                setSelected(index);
                observe("select", index);
              }}
              title={title}
              description={text}
              status={ready && <Chip color="success">{copy.ready}</Chip>}
            />
          </ListRow>
        ))}
      </RecordGroup>
      {opened && (
        <section aria-label={copy.recordOpened}>
          <RecordHeading title={opened.title} description={opened.text} />
          <Facts
            values={[
              [copy.owner, copy.ownerValue],
              [copy.scope, copy.scopeValue],
            ]}
          />
          <RecordBody>{copy.recordBody}</RecordBody>
        </section>
      )}
    </div>
  );
}
