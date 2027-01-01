import { type RefObject, useState } from "react";
import type { ComposerReference, Translate } from "@flame/component-sdk";
import { codeReference } from "@flame/component-sdk/view-reference";
import {
  Bell,
  CircleAlert,
  Eye,
  EyeClosed,
  Globe,
  MessagePlus,
  ScrollText,
  TerminalSquare,
  TextSelect,
} from "@flame/icons/react";
import { type IconGlyph, MoreMenu } from "@flame/ui";
import { ShareDialog } from "./share-dialog";
import type { TerminalScreen } from "./terminal-screen";

function firstLine(text: string) {
  return text.trimStart().split("\n", 1)[0]!.trim();
}

/** The text without the symbols that only the fonts of terminals have. */
function readable(text: string) {
  return text.replace(/\p{Co}+/gu, "").replace(/ +$/gm, "");
}

interface Capture {
  label: string;
  icon: IconGlyph;
  /** What the message calls it. */
  name: string;
  text: string;
  directory: string;
}

function readCaptures(screen: TerminalScreen, title: string): Capture[] {
  const captures: Capture[] = [];
  const selection = readable(screen.selection).trim();
  if (selection) {
    captures.push({
      label: "capture.selection",
      icon: TextSelect,
      name: firstLine(selection),
      text: selection,
      directory: screen.directory,
    });
  }
  const command = screen.commands.last();
  if (command) {
    const text = readable(command.text);
    captures.push({
      label: "capture.command",
      icon: TerminalSquare,
      name: firstLine(command.name ?? text),
      text,
      directory: command.directory,
    });
  }
  captures.push({
    label: "capture.screen",
    icon: ScrollText,
    name: title,
    text: readable(screen.visibleText),
    directory: screen.directory,
  });
  return captures;
}

/** Parts of the screen as it was when the menu opened. */
function CaptureItems({
  title,
  screen,
  onAttach,
  t,
}: {
  title: string;
  screen: TerminalScreen;
  onAttach(reference: ComposerReference): void;
  t: Translate;
}) {
  const [captures] = useState(() => readCaptures(screen, title));
  return captures.map(({ label, icon, name, text, directory }) => (
    <MoreMenu.Item
      key={label}
      icon={icon}
      label={t(label)}
      disabled={!text}
      onAfterClose={() =>
        onAttach({ label: name, text: codeReference(text, directory) })
      }
    />
  ));
}

/** Hands on what the terminal shows, as it is now or as it goes on. */
export function AttachMenu({
  title,
  screen,
  field,
  onAttach,
  share,
  t,
}: {
  title: string;
  screen: TerminalScreen;
  /** Where the reader types, in this terminal. */
  field: RefObject<HTMLElement | null>;
  onAttach(reference: ComposerReference): void;
  share: { isShared: boolean; onShare(isShared: boolean): void } | undefined;
  t: Translate;
}) {
  const [isAsking, setAsking] = useState(false);
  return (
    <>
      <MoreMenu icon={MessagePlus} label={t("attach")} origin={{ field }}>
        <CaptureItems title={title} screen={screen} onAttach={onAttach} t={t} />
        {share &&
          (share.isShared ? (
            <MoreMenu.Item
              icon={EyeClosed}
              label={t("unshare")}
              onClick={() => share.onShare(false)}
            />
          ) : (
            <MoreMenu.Item
              icon={Eye}
              label={t("output")}
              onAfterClose={() => setAsking(true)}
            />
          ))}
      </MoreMenu>
      <ShareDialog
        open={isAsking && share?.isShared === false}
        title={t("output")}
        description={t("outputDetail")}
        finalFocus={field}
        onCancel={() => setAsking(false)}
        onShare={() => {
          setAsking(false);
          share?.onShare(true);
        }}
        t={t}
      />
    </>
  );
}

/** What the screen offers to do, as it was when the menu opened. */
export function ScreenItems({
  screen,
  isProgram,
  onRemind,
  onReveal,
  onOpen,
  t,
}: {
  screen: TerminalScreen;
  /** The terminal ends with what runs in it. */
  isProgram: boolean;
  /** Not given while there is nothing to wait for, or the reader waits already. */
  onRemind: (() => void) | undefined;
  onReveal(line: number): void;
  onOpen: ((address: string, opener: HTMLElement) => void) | undefined;
  t: Translate;
}) {
  const [{ isRunning, failure, addresses }] = useState(() => ({
    isRunning: screen.commands.isRunning,
    failure: screen.commands.failure,
    addresses: screen.localAddresses,
  }));
  return (
    <>
      {onRemind && (isProgram || isRunning) && (
        <MoreMenu.Item
          icon={Bell}
          label={t("notify")}
          onAfterClose={onRemind}
        />
      )}
      {failure !== undefined && (
        <MoreMenu.Item
          icon={CircleAlert}
          label={t("jump")}
          onAfterClose={() => onReveal(failure)}
        />
      )}
      {onOpen &&
        addresses.map((address) => (
          <MoreMenu.Item
            key={address}
            icon={Globe}
            label={t("openAddress", { address: URL.parse(address)!.host })}
            onAfterClose={(opener) => onOpen(address, opener)}
          />
        ))}
    </>
  );
}
