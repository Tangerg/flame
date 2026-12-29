import type { Translate } from "@flame/component-sdk";
import { Bell, FileTerminal, Link, TextSelect } from "@flame/icons/react";
import { ToolStrip } from "@flame/ui";

/** What can be done with a terminal that has something on its screen. */
export function TerminalTools({
  reminder,
  links,
  onJump,
  capture,
  share,
  t,
}: {
  reminder:
    | { isArmed: boolean; isAsking: boolean; toggle(): Promise<void> }
    | undefined;
  links: { isShown: boolean; onShow(shown: boolean): void } | undefined;
  /** Goes back to the last command that failed. */
  onJump: ((trigger: HTMLElement) => void) | undefined;
  capture:
    | {
        hasSelection: boolean;
        onSelection(trigger: HTMLElement): void;
        onScreen(trigger: HTMLElement): void;
      }
    | undefined;
  share: { isShared: boolean; onShare(enabled: boolean): void } | undefined;
  t: Translate;
}) {
  return (
    <ToolStrip label={t("terminalControls")}>
      {reminder && (
        <ToolStrip.Toggle
          icon={Bell}
          label={t("notify")}
          pressedLabel={t("waiting")}
          pressed={reminder.isArmed}
          disabled={reminder.isAsking}
          onPressedChange={() => void reminder.toggle()}
        />
      )}
      {links && (
        <ToolStrip.Toggle
          icon={Link}
          label={t("links")}
          pressed={links.isShown}
          onPressedChange={links.onShow}
        />
      )}
      {onJump && (
        <ToolStrip.Action
          label={t("jump")}
          onClick={(event) => onJump(event.currentTarget)}
        />
      )}
      {capture && (
        <>
          <ToolStrip.Action
            icon={TextSelect}
            label={t("previewSelection")}
            style={{ marginInlineStart: "auto" }}
            disabled={!capture.hasSelection}
            onClick={(event) => capture.onSelection(event.currentTarget)}
          />
          <ToolStrip.Action
            icon={FileTerminal}
            label={t("previewOutput")}
            onClick={(event) => capture.onScreen(event.currentTarget)}
          />
        </>
      )}
      {share && (
        <ToolStrip.Toggle
          label={t("raw")}
          pressedLabel={t("unshare")}
          confirm={{
            description: t("rawDetail"),
            confirmLabel: t("share"),
            cancelLabel: t("common.cancel"),
          }}
          pressed={share.isShared}
          onPressedChange={share.onShare}
        />
      )}
    </ToolStrip>
  );
}
