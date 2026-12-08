import { useEffect, useState } from "react";
import {
  failureText,
  useTranslator,
  type bindOperations,
  type ComponentContext,
} from "@flame/component-sdk";
import {
  Button,
  Checkbox,
  FormActions,
  FormField,
  FormRow,
  Metadata,
  PanelSection,
  RecordBody,
  RecordGroup,
  RecordHeading,
  Select,
  Label,
  Input,
  ListBox,
} from "@flame/ui";
import type {
  MethodInputs,
  MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";
import {
  citationTarget,
  researchTarget,
  type Citation,
} from "./researchTarget";
import { citationPosition, QuoteSources } from "./QuoteSources";

const compare = "flame.knowledgebase/compare-quotes.v2";
type Input = MethodInputs[typeof compare];
type Result = MethodOutputs[typeof compare];
type Operations = ReturnType<
  typeof bindOperations<MethodInputs, MethodOutputs>
>;
const emptyOffer = {
  label: "",
  termsSource: "",
  currency: "",
  rate: "",
  commonQuantity: "",
  taxBasisPoints: "",
  taxIncluded: false,
};
type OfferDraft = typeof emptyOffer;

export function QuoteReview({
  context,
  project,
  operations,
  citations,
  refresh,
  t,
  onUse,
}: {
  context: ComponentContext;
  project: string;
  operations: Operations;
  citations: Citation[];
  refresh: number;
  t: ReturnType<typeof useTranslator>;
  onUse: (basis: string) => void;
}) {
  const views = context.views;
  const [providers, setProviders] = useState<string[]>([]);
  const [provider, setProvider] = useState("");
  const [currency, setCurrency] = useState("");
  const [unit, setUnit] = useState("");
  const [drafts, setDrafts] = useState<Record<string, OfferDraft>>({});
  const [selected, setSelected] = useState<Input>();
  const [reply, setReply] = useState<{
    revision: number;
    request: Input;
    result?: Result;
    error?: string;
  }>();
  const [providerError, setProviderError] = useState<string>();
  const sources = [
    ...new Map(
      citations.map((citation) => [
        researchTarget(citationTarget(project, citation)),
        citation,
      ]),
    ),
  ];
  const cells = sources.flatMap(([key, price]) => {
    if (price.firstColumn === undefined) return [];
    const terms = new Map(
      sources.filter(
        ([sourceKey, source]) =>
          sourceKey !== key &&
          source.documentId === price.documentId &&
          String(source.revision) === String(price.revision),
      ),
    );
    return [{ key, price, terms }];
  });
  const available = cells.length >= 2;

  useEffect(() => {
    const owner = context.binding;
    if (!owner || !available) return;
    const reader = new AbortController();
    void context
      .track((signal) =>
        context.runtime.plugins.resolveRequirements(
          {
            installationId: owner.installationId,
            digest: owner.digest,
            contribution: owner.contribution,
          },
          AbortSignal.any([reader.signal, signal]),
        ),
      )
      .then(
        (result) => {
          if (reader.signal.aborted) return;
          setProviderError(undefined);
          setProviders(
            result.data
              .find((requirement) => requirement.id === "quote-comparison")
              ?.bindings.map((binding) => binding.installationId) ?? [],
          );
        },
        (cause) => {
          if (reader.signal.aborted) return;
          setProviders([]);
          setProviderError(failureText(cause));
        },
      );
    return () => reader.abort();
  }, [available, context, refresh]);

  const installation = providers.includes(provider)
    ? provider
    : providers.length === 1
      ? providers[0]
      : "";
  const named = cells.flatMap((cell) => {
    const draft = drafts[cell.key];
    return draft?.label.trim() ? [{ ...cell, draft }] : [];
  });
  const offers = named.flatMap(({ price, terms, draft }) => {
    const termsSource = terms.get(draft.termsSource);
    if (!termsSource) return [];
    return [
      {
        price,
        termsSource,
        label: draft.label.trim(),
        terms: {
          currency: draft.currency.trim().toUpperCase(),
          rate: draft.rate.trim(),
          commonQuantity: draft.commonQuantity.trim(),
          taxBasisPoints: draft.taxBasisPoints.trim()
            ? Number(draft.taxBasisPoints)
            : NaN,
          taxIncluded: draft.taxIncluded,
        },
      },
    ];
  });
  const request = {
    project,
    analysisInstallation: installation,
    basis: { currency: currency.trim().toUpperCase(), unit: unit.trim() },
    offers,
  };
  const current =
    selected !== undefined &&
    JSON.stringify(request) === JSON.stringify(selected)
      ? selected
      : undefined;
  useEffect(() => {
    if (!current) return;
    const reader = new AbortController();
    void operations.query(compare, current, reader.signal).then(
      (result) => {
        if (!reader.signal.aborted)
          setReply({ revision: refresh, request: current, result });
      },
      (cause) => {
        if (!reader.signal.aborted)
          setReply({
            revision: refresh,
            request: current,
            error: failureText(cause),
          });
      },
    );
    return () => reader.abort();
  }, [current, operations, refresh]);
  const visible =
    reply?.request === current && reply?.revision === refresh
      ? reply
      : undefined;
  const result = visible?.result;
  const valid =
    installation &&
    request.basis.currency.length === 3 &&
    request.basis.unit &&
    offers.length >= 2 &&
    offers.length === named.length &&
    offers.every(
      ({ terms }) =>
        terms.currency.length === 3 &&
        terms.rate &&
        terms.commonQuantity &&
        Number.isInteger(terms.taxBasisPoints) &&
        terms.taxBasisPoints >= 0 &&
        terms.taxBasisPoints <= 10000,
    );
  const setTerm = <K extends keyof OfferDraft>(
    key: string,
    name: K,
    value: OfferDraft[K],
  ) =>
    setDrafts((all) => ({
      ...all,
      [key]: { ...(all[key] ?? emptyOffer), [name]: value },
    }));

  if (!available) return null;
  return (
    <PanelSection title={t("quoteTitle")}>
      {providerError && <p role="alert">{providerError}</p>}
      {!providers.length ? (
        <Metadata>{t("quoteEnableAnalysis")}</Metadata>
      ) : (
        <>
          {providers.length > 1 && (
            <FormField label={t("quoteProvider")}>
              <Select
                placeholder={t("quoteProvider")}
                value={installation || null}
                onValueChange={(value) => value !== null && setProvider(value)}
                items={providers.map((id) => ({ value: id, label: id }))}
              >
                <Select.Trigger aria-label={t("quoteProvider")}>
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
            </FormField>
          )}
          <FormRow>
            <FormField label={t("quoteTargetCurrency")}>
              <Input
                value={currency}
                onChange={(event) => setCurrency(event.target.value)}
              />
            </FormField>
            <FormField label={t("quoteUnit")}>
              <Input
                value={unit}
                onChange={(event) => setUnit(event.target.value)}
              />
            </FormField>
          </FormRow>
          {cells.map(({ price, key, terms }) => {
            const draft = drafts[key] ?? emptyOffer;
            return (
              <RecordGroup key={key}>
                <Metadata>
                  {price.documentId} · v{String(price.revision)} ·{" "}
                  {citationPosition(price)}
                </Metadata>
                <FormField label={t("quoteOffer")}>
                  <Input
                    value={draft.label}
                    onChange={(event) =>
                      setTerm(key, "label", event.target.value)
                    }
                  />
                </FormField>
                {draft.label.trim() && (
                  <>
                    {terms.size ? (
                      <FormField label={t("quoteTermsSource")}>
                        <Select
                          placeholder={t("quoteTermsSource")}
                          value={
                            terms.has(draft.termsSource)
                              ? draft.termsSource
                              : null
                          }
                          onValueChange={(value) =>
                            value !== null && setTerm(key, "termsSource", value)
                          }
                          items={[...terms].map(([value, source]) => ({
                            value,
                            label: citationPosition(source),
                          }))}
                        >
                          <Select.Trigger aria-label={t("quoteTermsSource")}>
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
                      </FormField>
                    ) : (
                      <Metadata>{t("quoteSelectTerms")}</Metadata>
                    )}
                    <FormRow>
                      <FormField label={t("quoteSourceCurrency")}>
                        <Input
                          value={draft.currency}
                          onChange={(event) =>
                            setTerm(key, "currency", event.target.value)
                          }
                        />
                      </FormField>
                      <FormField label={t("quoteRate")}>
                        <Input
                          value={draft.rate}
                          inputMode="decimal"
                          onChange={(event) =>
                            setTerm(key, "rate", event.target.value)
                          }
                        />
                      </FormField>
                      <FormField label={t("quoteQuantity")}>
                        <Input
                          value={draft.commonQuantity}
                          inputMode="decimal"
                          onChange={(event) =>
                            setTerm(key, "commonQuantity", event.target.value)
                          }
                        />
                      </FormField>
                    </FormRow>
                    <FormRow>
                      <FormField label={t("quoteTax")}>
                        <Input
                          value={draft.taxBasisPoints}
                          inputMode="numeric"
                          onChange={(event) =>
                            setTerm(key, "taxBasisPoints", event.target.value)
                          }
                        />
                      </FormField>
                      <Checkbox
                        checked={draft.taxIncluded}
                        onCheckedChange={(checked) =>
                          setTerm(key, "taxIncluded", checked)
                        }
                      >
                        <Checkbox.Content>
                          <Checkbox.Control>
                            <Checkbox.Indicator />
                          </Checkbox.Control>
                          <Label>{t("quoteTaxIncluded")}</Label>
                        </Checkbox.Content>
                      </Checkbox>
                    </FormRow>
                  </>
                )}
              </RecordGroup>
            );
          })}
          <FormActions label={t("quoteTitle")}>
            <Button
              disabled={!valid || (!!current && !visible)}
              onClick={() => setSelected(request)}
              variant="ghost"
            >
              {t("quoteCompare")}
            </Button>
          </FormActions>
        </>
      )}
      {visible?.error && <p role="alert">{visible.error}</p>}
      {result?.rows.map((row, index) => (
        <RecordGroup key={index}>
          <RecordHeading
            title={row.label}
            description={
              row.calculation?.unitPrice !== undefined
                ? `${row.calculation.unitPrice} ${result.basis.currency}/${result.basis.unit}`
                : t(
                    row.calculation?.state === "invalid_price"
                      ? "quoteInvalidPrice"
                      : row.calculation?.state === "invalid_terms"
                        ? "quoteInvalidTerms"
                        : row.state,
                  )
            }
          />
          <QuoteSources
            project={project}
            price={row.evidence}
            terms={row.termsEvidence}
            t={t}
            open={
              views &&
              ((target, opener) =>
                views.open(context.component.componentId, target, opener))
            }
          />
        </RecordGroup>
      ))}
      {result?.rule && <Metadata>{result.rule}</Metadata>}
      {result?.summary && (
        <>
          <RecordBody>
            {t("quoteSpread", {
              lowest: result.summary.lowest,
              highest: result.summary.highest,
              spread: result.summary.spread,
              currency: result.basis.currency,
              unit: result.basis.unit,
            })}
          </RecordBody>
          {current &&
            result.rows.every(
              (row) => row.calculation?.state === "comparable",
            ) && (
              <Button
                onClick={() => {
                  const lines = result.rows.map((row, index) => {
                    const { terms } = current.offers[index];
                    return t("quoteBasisLine", {
                      label: row.label,
                      price: row.evidence?.excerpt ?? "",
                      sourceCurrency: terms.currency,
                      rate: terms.rate,
                      quantity: terms.commonQuantity,
                      tax: String(terms.taxBasisPoints),
                      taxIncluded: t(
                        terms.taxIncluded
                          ? "quoteTaxIncluded"
                          : "quoteTaxExcluded",
                      ),
                      unitPrice: row.calculation?.unitPrice ?? "",
                      currency: result.basis.currency,
                      unit: result.basis.unit,
                    });
                  });
                  onUse([...lines, result.rule].join("\n"));
                }}
                variant="ghost"
              >
                {t("quoteUse")}
              </Button>
            )}
        </>
      )}
    </PanelSection>
  );
}
