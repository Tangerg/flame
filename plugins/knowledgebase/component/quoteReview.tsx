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
  Select,
  TextField,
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

const compare = "flame.knowledgebase/compare-quotes.v1";
type Input = MethodInputs[typeof compare];
type Result = MethodOutputs[typeof compare];
type Operations = ReturnType<
  typeof bindOperations<MethodInputs, MethodOutputs>
>;
const emptyOffer = {
  label: "",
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
  const cells = citations.flatMap((price) =>
    price.firstColumn === undefined
      ? []
      : [{ price, key: researchTarget(citationTarget(project, price)) }],
  );
  const uniqueCells = [
    ...new Map(cells.map((cell) => [cell.key, cell])).values(),
  ];
  const available = uniqueCells.length >= 2;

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
  const offers = uniqueCells.flatMap(({ price, key }) => {
    const draft = drafts[key];
    if (!draft?.label.trim()) return [];
    return [
      {
        price,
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
                label={t("quoteProvider")}
                value={installation || null}
                onValueChange={setProvider}
                options={providers.map((id) => ({ value: id, label: id }))}
              />
            </FormField>
          )}
          <FormRow>
            <FormField label={t("quoteTargetCurrency")}>
              <TextField
                value={currency}
                maxLength={3}
                onChange={(event) => setCurrency(event.target.value)}
              />
            </FormField>
            <FormField label={t("quoteUnit")}>
              <TextField
                value={unit}
                maxLength={48}
                onChange={(event) => setUnit(event.target.value)}
              />
            </FormField>
          </FormRow>
          {uniqueCells.map(({ price, key }) => {
            const draft = drafts[key] ?? emptyOffer;
            return (
              <RecordGroup key={key}>
                <Metadata>
                  {price.documentId} · v{String(price.revision)} ·{" "}
                  {String(price.page)}:{String(price.firstLine)} ·{" "}
                  {String(price.firstColumn)}–{String(price.lastColumn)}
                </Metadata>
                <FormField label={t("quoteOffer")}>
                  <TextField
                    value={draft.label}
                    maxLength={120}
                    onChange={(event) =>
                      setTerm(key, "label", event.target.value)
                    }
                  />
                </FormField>
                {draft.label.trim() && (
                  <>
                    <FormRow>
                      <FormField label={t("quoteSourceCurrency")}>
                        <TextField
                          value={draft.currency}
                          maxLength={3}
                          onChange={(event) =>
                            setTerm(key, "currency", event.target.value)
                          }
                        />
                      </FormField>
                      <FormField label={t("quoteRate")}>
                        <TextField
                          value={draft.rate}
                          inputMode="decimal"
                          maxLength={24}
                          onChange={(event) =>
                            setTerm(key, "rate", event.target.value)
                          }
                        />
                      </FormField>
                      <FormField label={t("quoteQuantity")}>
                        <TextField
                          value={draft.commonQuantity}
                          inputMode="decimal"
                          maxLength={24}
                          onChange={(event) =>
                            setTerm(key, "commonQuantity", event.target.value)
                          }
                        />
                      </FormField>
                    </FormRow>
                    <FormRow>
                      <FormField label={t("quoteTax")}>
                        <TextField
                          value={draft.taxBasisPoints}
                          inputMode="numeric"
                          maxLength={5}
                          onChange={(event) =>
                            setTerm(key, "taxBasisPoints", event.target.value)
                          }
                        />
                      </FormField>
                      <Checkbox
                        label={t("quoteTaxIncluded")}
                        checked={draft.taxIncluded}
                        onCheckedChange={(checked) =>
                          setTerm(key, "taxIncluded", checked)
                        }
                      />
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
            >
              {t("quoteCompare")}
            </Button>
          </FormActions>
        </>
      )}
      {visible?.error && <p role="alert">{visible.error}</p>}
      {result?.rows.map((row, index) => (
        <RecordGroup key={index}>
          <RecordBody>
            {row.label} ·{" "}
            {row.calculation?.unitPrice !== undefined
              ? `${row.calculation.unitPrice} ${result.basis.currency}/${result.basis.unit}`
              : t(
                  row.calculation?.state === "invalid_price"
                    ? "quoteInvalidPrice"
                    : row.calculation?.state === "invalid_terms"
                      ? "quoteInvalidTerms"
                      : row.state,
                )}
          </RecordBody>
          {row.evidence && (
            <Button
              onClick={(event) =>
                context.views?.open(
                  context.component.componentId,
                  researchTarget(citationTarget(project, row.evidence!)),
                  event.currentTarget,
                )
              }
            >
              {row.evidence.title} · {String(row.evidence.page)}:
              {String(row.evidence.firstLine)} · {row.evidence.excerpt}
            </Button>
          )}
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
              >
                {t("quoteUse")}
              </Button>
            )}
        </>
      )}
    </PanelSection>
  );
}
