import { type RefObject } from "react";
import { Refresh, ChevronLeft } from "@flame/icons/react";
import { type Translate } from "@flame/component-sdk";
import {
  DocumentBody,
  Disclosure,
  Facts,
  PanelTitle,
  RecordBody,
  Toolbar,
  Button,
  Tooltip,
  Icon,
} from "@flame/ui";
import { type SkillDetail } from "@flame/runtime-client/wire";
import { type SkillsState } from "./useSkills";

export function SkillDocumentToolbar({
  t,
  opened,
  titleId,
  onRefresh,
  onBack,
}: {
  t: Translate;
  opened: NonNullable<SkillsState["opened"]>;
  titleId: string;
  onRefresh(): void;
  onBack(): void;
}) {
  return (
    <Toolbar
      label={t("document.toolbar")}
      actions={
        <Tooltip>
          <Button
            aria-label={t("document.refresh")}
            onClick={onRefresh}
            variant="ghost"
            isIconOnly
            isPending={opened.loading}
            size="md"
          >
            <Icon glyph={Refresh} size="md" />
          </Button>
          <Tooltip.Content>{t("document.refresh")}</Tooltip.Content>
        </Tooltip>
      }
    >
      <Tooltip>
        <Button
          aria-label={t("document.back")}
          onClick={onBack}
          variant="ghost"
          isIconOnly
          size="sm"
        >
          <Icon glyph={ChevronLeft} size="sm" />
        </Button>
        <Tooltip.Content>{t("document.back")}</Tooltip.Content>
      </Tooltip>
      <PanelTitle id={titleId} size="sm" aria-level={2}>
        {opened.name}
      </PanelTitle>
    </Toolbar>
  );
}

export function SkillDocument({
  t,
  document,
  instructionsRef,
}: {
  t: Translate;
  document: SkillDetail;
  instructionsRef: RefObject<HTMLElement | null>;
}) {
  return (
    <>
      {document.description && <RecordBody>{document.description}</RecordBody>}
      <section
        ref={instructionsRef}
        aria-label={t("instructions.for", { name: document.name })}
      >
        <DocumentBody>
          <RecordBody>{document.instructions}</RecordBody>
        </DocumentBody>
      </section>
      <Disclosure>
        <Disclosure.Heading>
          <Disclosure.Trigger>
            {t("document.source")}
            <Disclosure.Indicator />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <Disclosure.Content>
          <Disclosure.Body>
            <Facts
              values={[
                [t("fact.scope"), t(`scope.${document.scope}`)],
                [t("fact.sourcePath"), document.path],
                [t("fact.revision"), document.revision],
                [t("fact.installation"), document.installation?.installationId],
                [t("fact.release"), document.installation?.digest],
              ]}
            />
          </Disclosure.Body>
        </Disclosure.Content>
      </Disclosure>
    </>
  );
}
