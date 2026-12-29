import type { RefObject } from "react";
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
import type { PageCapture, ScreenCapture } from "./snapshot";

/** What can be done with the page on show. Each browser offers its own part of it. */
export function PageTools({
  triggers,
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
  share:
    | { document: number; isShared: boolean; onShare(enabled: boolean): void }
    | undefined;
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
            ref={triggers.inspect}
            icon={Crosshair}
            label={t("inspect")}
            pressed={inspect.isPicking}
            onPressedChange={inspect.onPick}
          />
          <ToolStrip.Action
            icon={Bug}
            ref={triggers.diagnostics}
            label={t("diagnostics")}
            onClick={inspect.onDiagnose}
          />
        </>
      )}
      <ToolStrip.Action
        icon={TextSelect}
        ref={triggers.selection}
        label={t("previewSelection")}
        onClick={onSelection}
      />
      {onScreenshot && (
        <ToolStrip.Action
          icon={Camera}
          ref={triggers.screenshot}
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
      {share && (
        <ToolStrip.Toggle
          key={share.document}
          label={t("body")}
          pressedLabel={t("unshare")}
          confirm={{
            description: t("bodyDetail"),
            confirmLabel: t("share"),
            cancelLabel: t("common.cancel"),
          }}
          pressed={share.isShared}
          onPressedChange={share.onShare}
        />
      )}
    </>
  );
}
