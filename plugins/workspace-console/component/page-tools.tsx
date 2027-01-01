import { type RefObject, useRef, useState } from "react";
import type { Translate } from "@flame/component-sdk";
import {
  Bug,
  Camera,
  Crosshair,
  ExternalLink,
  Search,
  TextSelect,
} from "@flame/icons/react";
import { ToolStrip } from "@flame/ui";
import { ShareDialog } from "./share-dialog";
import type { PageCapture, ScreenCapture } from "./snapshot";

interface PageSharing {
  /** What is on screen. */
  document: number;
  isShared: boolean;
  onShare(enabled: boolean): void;
}

/** Asks for the page on show. The question goes when another one comes. */
function ShareToggle({
  document,
  isShared,
  onShare,
  t,
}: PageSharing & { t: Translate }) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [asked, ask] = useState<number>();
  return (
    <>
      <ToolStrip.Toggle
        ref={trigger}
        label={t("body")}
        pressedLabel={t("unshare")}
        aria-haspopup={isShared ? undefined : "dialog"}
        pressed={isShared}
        onPressedChange={(share) => {
          if (share) {
            ask(document);
          } else {
            onShare(false);
          }
        }}
      />
      <ShareDialog
        open={asked === document && !isShared}
        title={t("body")}
        description={t("bodyDetail")}
        finalFocus={trigger}
        onCancel={() => ask(undefined)}
        onShare={() => {
          ask(undefined);
          onShare(true);
        }}
        t={t}
      />
    </>
  );
}

/** What can be done with the page on show. Each browser offers its own part of it. */
export function PageTools({
  triggers: {
    inspect: inspectRef,
    diagnostics: diagnosticsRef,
    selection: selectionRef,
    screenshot: screenshotRef,
  },
  external,
  find,
  inspect,
  share,
  onSelection,
  onScreenshot,
  t,
}: {
  /** Take the focus back from what the tools show. */
  triggers: Record<
    (PageCapture | ScreenCapture)["kind"],
    RefObject<HTMLButtonElement | null>
  >;
  /** The address to open in the reader's own browser. */
  external: string | undefined;
  find: { isOpen: boolean; onToggle(): void } | undefined;
  inspect:
    | {
        isPicking: boolean;
        onPick(picking: boolean): void;
        onDiagnose(): void;
      }
    | undefined;
  share: PageSharing | undefined;
  onSelection(): void;
  onScreenshot: (() => void) | undefined;
  t: Translate;
}) {
  return (
    <>
      {find && (
        <ToolStrip.Action
          icon={Search}
          aria-expanded={find.isOpen}
          label={t("find")}
          onClick={find.onToggle}
        />
      )}
      {inspect && (
        <>
          <ToolStrip.Toggle
            ref={inspectRef}
            icon={Crosshair}
            label={t("inspect")}
            pressed={inspect.isPicking}
            onPressedChange={inspect.onPick}
          />
          <ToolStrip.Action
            icon={Bug}
            ref={diagnosticsRef}
            label={t("diagnostics")}
            onClick={inspect.onDiagnose}
          />
        </>
      )}
      <ToolStrip.Action
        icon={TextSelect}
        ref={selectionRef}
        label={t("previewSelection")}
        onClick={onSelection}
      />
      {onScreenshot && (
        <ToolStrip.Action
          icon={Camera}
          ref={screenshotRef}
          label={t("screenshot")}
          onClick={onScreenshot}
        />
      )}
      {external && (
        <ToolStrip.Link
          label={t("external")}
          icon={ExternalLink}
          href={external}
        />
      )}
      {share && <ShareToggle {...share} t={t} />}
    </>
  );
}
