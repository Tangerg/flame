import type { InstalledPackage } from "@/features/plugins/adapters/packages";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, useState } from "react";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import { checkRequest, INSTALLATION_SCOPE } from "@flame/runtime-client";
import {
  type PluginPoint,
  type PluginPointValue,
  type ResolvePluginPointRequest,
} from "@flame/runtime-client/wire";
import {
  Button,
  CodeBlock,
  FormField,
  FormRow,
  Metadata,
  PanelSection,
  Alert,
  Icon,
  Input,
  TextArea,
  vocab,
} from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { useCodeActionLabels } from "@/ui/index";
import { type PackageOperations, releaseID } from "@/features/plugins/adapters/packages";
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
      const request = checkRequest("bindings.point", {
        owner: releaseID(installation),
        pointId: point.id,
        target: { scope: point.scope, reference },
        attributes: parseJSON(attributes),
        ...(order.trim() ? { order: parseJSON(order) } : {}),
      });
      const result = await operations.track(() => operations.bindings.point(request, signal));
      if (!signal.aborted)
        setRead({ operations, accepted: { request, bindings: result.matches }, pending: false });
    } catch (error) {
      if (!signal.aborted)
        setRead((previous) => ({
          operations,
          accepted: previous?.operations === operations ? previous.accepted : undefined,
          pending: false,
          error: error instanceof Error ? error.message : t("packages.points.failed"),
        }));
    }
  }

  return (
    <PanelSection
      title={`${point.id} · ${t("packages.points.title")}`}
      description={t("packages.points.readOnly")}
      actions={
        <Button
          disabled={!reference || operations.signal.aborted}
          onClick={() => void inspect()}
          variant="tertiary"
          size="sm"
          isPending={current?.pending}
        >
          {t("packages.points.inspect")}
        </Button>
      }
    >
      <Metadata>
        {point.contract} · {point.composition} · {point.scope} · {point.ordering}
      </Metadata>
      <Metadata>
        {t(point.optional ? "packages.requirements.optional" : "packages.requirements.required")}
      </Metadata>
      <FormField label={t("packages.points.target")}>
        <Input
          aria-label={t("packages.points.target")}
          placeholder={t("packages.points.target")}
          value={reference}
          onChange={(event) => setReference(event.target.value)}
        />
      </FormField>
      <FormRow>
        <FormField label={t("packages.points.attributes")}>
          <TextArea
            rows={3}
            aria-label={t("packages.points.attributes")}
            value={attributes}
            onChange={(event) => setAttributes(event.target.value)}
            spellCheck={false}
            autoCorrect="off"
            autoCapitalize="none"
            {...stylex.props(vocab.mono)}
          />
        </FormField>
        {point.ordering === "explicitList" && (
          <FormField label={t("packages.points.order")}>
            <TextArea
              rows={3}
              aria-label={t("packages.points.order")}
              value={order}
              onChange={(event) => setOrder(event.target.value)}
              spellCheck={false}
              autoCorrect="off"
              autoCapitalize="none"
              {...stylex.props(vocab.mono)}
            />
          </FormField>
        )}
      </FormRow>
      {current?.error && (
        <Alert status="warning">
          <Alert.Indicator />
          <Alert.Content>
            <Alert.Description>{current.error}</Alert.Description>
          </Alert.Content>
        </Alert>
      )}
      {current?.accepted ? (
        <>
          <Metadata>{t("packages.points.lastInspected")}</Metadata>
          <CodeBlock label={t("packages.points.lastInspected")} language="json" labels={codeLabels}>
            {stringifyJSON(current.accepted)}
          </CodeBlock>
        </>
      ) : (
        <Metadata>{t("packages.requirements.unread")}</Metadata>
      )}
    </PanelSection>
  );
}
