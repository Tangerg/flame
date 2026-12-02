import { useTranslator } from "@flame/component-sdk";
import { RecordGroup } from "@flame/ui";
import { QuoteSources, type QuoteSource } from "../../../plugins/knowledgebase/component/QuoteSources";
import { en } from "../../../plugins/knowledgebase/component/locales/en";
import { zh } from "../../../plugins/knowledgebase/component/locales/zh";
import { type LabExampleProps } from "./story";

const catalogs = { en, zh };

const price: QuoteSource = {
  documentId: "supplier-north-quote",
  title: "Northern Supply consolidated October quotation · 华北采购设备报价明细",
  revision: 3,
  page: 2,
  firstLine: 11,
  lastLine: 11,
  firstColumn: 18,
  lastColumn: 23,
  excerpt: "420.00",
  needsRecheck: false,
  source: "supplier-north-quote.txt",
};

const terms: QuoteSource = {
  documentId: "supplier-north-terms",
  title: "Freight and tax schedule · 运输与税费条款",
  revision: 4,
  page: 5,
  firstLine: 6,
  lastLine: 7,
  excerpt: "The quoted price covers 12 units. Freight is listed separately.\n报价包含十二件，运费单列。",
  needsRecheck: false,
  source: "supplier-north-terms.txt",
};

export function QuoteSourcesExample({ locale, observe }: LabExampleProps) {
  const t = useTranslator(catalogs, locale);
  return (
    <RecordGroup>
      <QuoteSources
        project="supplier-comparison"
        price={price}
        terms={terms}
        t={t}
        open={(target) => observe("open.source", target)}
      />
    </RecordGroup>
  );
}
