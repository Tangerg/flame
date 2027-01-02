import { useLayoutEffect, useRef, useState } from "react";
import { parseJSON, prettyJSON } from "@frame/sdk/json";
import { checkRequest, INSTALLATION_SCOPE } from "@flame/runtime-client";
import type {
  PluginPoint,
  PluginPointValue,
  ResolvePluginPointRequest,
} from "@flame/runtime-client/wire";
import {
  CodeField,
  Button,
  CodeBlock,
  FormField,
  FormRow,
  Input,
  Metadata,
  Notice,
  PanelSection,
} from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { failureText } from "@/lib/rpcErrors";
import { useCodeActionLabels } from "@/ui/atoms/index";
import {
  type InstalledPackage,
  type PackageOperations,
  releaseID,
} from "@/features/plugins/application/packages";
type Read = {
  operations: PackageOperations;
  accepted?: { request: ResolvePluginPointRequest; bindings: PluginPointValue[] };
  pending: boolean;
  error?: string;
};

export function PointInspection({
  installation,
  operations,
}: {
  installation: InstalledPackage;
  operations: PackageOperations;
}) {
  return installation.release.points.map((point) => (
    <InspectPoint
      key={`${installation.selected.digest}/${point.id}`}
      installation={installation}
      point={point}
      operations={operations}
    />
  ));
}

function pointRequest(
  installation: InstalledPackage,
  { id, scope }: PluginPoint,
  reference: string,
  attributes: string,
  order: string,
) {
  return checkRequest("bindings.point", {
    owner: releaseID(installation),
    pointId: id,
    target: { scope, reference },
    attributes: parseJSON(attributes),
    ...(order.trim() ? { order: parseJSON(order) } : {}),
  });
}

function InspectPoint({
  installation,
  point,
  operations,
}: {
  installation: InstalledPackage;
  point: PluginPoint;
  operations: PackageOperations;
}) {
  const t = useT();
  const codeLabels = useCodeActionLabels();
  const [reference, setReference] = useState(() =>
    point.scope === INSTALLATION_SCOPE ? installation.id : "",
  );
  const [attributes, setAttributes] = useState("{}");
  const [order, setOrder] = useState("");
  const [read, setRead] = useState<Read>();
  const controller = useRef<{ operations: PackageOperations; value: AbortController }>(undefined);
  useLayoutEffect(
    () => () => {
      if (controller.current?.operations === operations) controller.current.value.abort();
    },
    [operations],
  );
  const current = read?.operations === operations ? read : undefined;

  async function inspect() {
    controller.current?.value.abort();
    const owned = new AbortController();
    controller.current = { operations, value: owned };
    const signal = AbortSignal.any([owned.signal, operations.signal]);
    if (signal.aborted) return;
    setRead((previous) => ({
      operations,
      accepted: previous?.operations === operations ? previous.accepted : undefined,
      pending: true,
    }));
    try {
      const request = pointRequest(installation, point, reference, attributes, order);
      const result = await operations.track(() => operations.bindings.point(request, signal));
      if (!signal.aborted) {
        setRead({ operations, accepted: { request, bindings: result.matches }, pending: false });
      }
    } catch (failure) {
      if (signal.aborted) return;
      const reason = failure instanceof Error ? failure.message : t("common.failed");
      const error = failureText(t, failure, reason);
      setRead((previous) => ({
        operations,
        accepted: previous?.operations === operations ? previous.accepted : undefined,
        pending: false,
        error,
      }));
    }
  }

  return (
    <PanelSection
      title={`${point.id} · ${t("plugins.points.title")}`}
      actions={
        <Button
          disabled={!reference || operations.signal.aborted}
          onClick={() => void inspect()}
          variant="tertiary"
          size="sm"
          isPending={current?.pending}
        >
          {t("plugins.points.inspect")}
        </Button>
      }
    >
      <Metadata>
        {[
          point.contract,
          point.composition,
          point.scope,
          point.ordering,
          point.optional && t("plugins.requirements.optional"),
        ]
          .filter(Boolean)
          .join(" · ")}
      </Metadata>
      <FormField label={t("plugins.points.target")}>
        <Input value={reference} onChange={(event) => setReference(event.target.value)} />
      </FormField>
      <FormRow>
        <CodeField
          label={t("plugins.points.attributes")}
          rows={3}
          value={attributes}
          onValueChange={setAttributes}
        />
        {point.ordering === "explicitList" && (
          <CodeField
            label={t("plugins.points.order")}
            rows={3}
            value={order}
            onValueChange={setOrder}
          />
        )}
      </FormRow>
      {current?.error && <Notice status="danger">{current.error}</Notice>}
      {current?.accepted && (
        <CodeBlock
          label={t("plugins.points.lastInspected")}
          caption={t("plugins.points.lastInspected")}
          language="json"
          labels={codeLabels}
        >
          {prettyJSON(current.accepted)}
        </CodeBlock>
      )}
    </PanelSection>
  );
}
