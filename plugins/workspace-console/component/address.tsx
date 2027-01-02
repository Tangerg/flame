import { type RefObject, useEffect, useState } from "react";
import type { Translate, WorkbenchContext } from "@flame/component-sdk";
import { AddressBar, type AddressBarProps, Notice } from "@flame/ui";

export type Engine = "WebKit" | "Chrome";

const choices: Record<Engine, { label: string; detail: string }> = {
  WebKit: { label: "openWebKit", detail: "nativeDetail" },
  Chrome: { label: "openChrome", detail: "chromeDetail" },
};

export function webAddress(value: string) {
  const url = URL.parse(value);
  return url &&
    ["http:", "https:"].includes(url.protocol) &&
    !url.hostname.includes("%") &&
    !url.username &&
    !url.password
    ? url
    : null;
}

export function typedAddress(value: string) {
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(value)) return webAddress(value);
  const local = /^(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?(?:[/?#]|$)/i.test(
    value,
  );
  return webAddress((local ? "http://" : "https://") + value);
}

export type AddressEntry = {
  value: string;
  kind: "editing" | "invalid" | "queued" | "submitted";
};

/** The address that the reader or another view asked for, until its page is shown. */
export function useAddressEntry(views: WorkbenchContext["views"]) {
  const [entry, setEntry] = useState<AddressEntry>();
  useEffect(
    () =>
      views?.subscribeTarget((value) => {
        const url = webAddress(value);
        if (!url) return;
        setEntry({ value: url.href, kind: "queued" });
        views.replaceTarget?.(null);
      }),
    [views],
  );
  // The previous document may keep painting during navigation. A commit can
  // retire the submitted address, but must never overwrite a newer edit.
  function settle(success: boolean) {
    setEntry((current) => {
      if (current?.kind !== "submitted") return current;
      return success ? undefined : { ...current, kind: "editing" };
    });
  }
  return { entry, setEntry, settle };
}

/** The address field, beside the controls of the open browser or the choice of one to open. */
export function BrowserAddress({
  ref,
  value,
  entry,
  onEntry,
  engines: [engine, other],
  controls,
  isPending,
  problem,
  onDismiss,
  onSubmit,
  t,
}: {
  ref: RefObject<HTMLInputElement | null>;
  value: string;
  entry: AddressEntry | undefined;
  onEntry(entry: AddressEntry | undefined): void;
  /** The browsers that can be opened, the preferred one first. */
  engines: [Engine, Engine?];
  controls: AddressBarProps["controls"];
  isPending: boolean;
  problem: string | undefined;
  onDismiss(): void;
  onSubmit(engine: Engine): void;
  t: Translate;
}) {
  return (
    <AddressBar
      ref={ref}
      label={t("address")}
      placeholder={t("enterAddress")}
      value={value}
      error={entry?.kind === "invalid" && t("invalidAddress")}
      isPending={isPending}
      submitLabel={t(controls ? "go" : choices[engine].label)}
      onSubmit={() => onSubmit(engine)}
      onValueChange={(typed) => {
        if (problem) onDismiss();
        onEntry({ value: typed, kind: "editing" });
      }}
      onRevert={
        entry && entry.kind !== "submitted"
          ? () => {
              onDismiss();
              onEntry(undefined);
            }
          : undefined
      }
      feedback={
        problem && (
          <Notice
            status="danger"
            dismiss={{
              label: t("common.close"),
              onClick: onDismiss,
              finalFocus: ref,
            }}
          >
            {problem}
          </Notice>
        )
      }
      {...(controls
        ? { controls }
        : {
            alternate: other && {
              menuLabel: t("otherBrowser"),
              label: t(choices[other].label),
              detail: t(choices[other].detail),
              onSelect: () => onSubmit(other),
            },
          })}
    />
  );
}
