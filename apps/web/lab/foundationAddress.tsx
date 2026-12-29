import { AddressBar } from "@flame/ui";
import { useRef, useState } from "react";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

interface ReadingHistory {
  title: string;
  pages: string[];
  index: number;
}

const home = "https://example.org/";
const guide = home + "guide";

export function AddressBarExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const field = useRef<HTMLInputElement>(null);
  const [history, setHistory] = useState<ReadingHistory | undefined>(
    variant === views.ready.id || variant === views.pending.id
      ? { title: copy.reader, pages: [home, guide], index: 1 }
      : undefined,
  );
  const invalid = variant === views.invalid.id;
  const [draft, setDraft] = useState<string | undefined>(invalid ? "my guide" : undefined);
  const [error, setError] = useState(invalid);
  const [pending, setPending] = useState(variant === views.pending.id);
  const value = draft ?? (history ? history.pages[history.index]! : home);

  function revert() {
    setDraft(undefined);
    setError(false);
  }
  function reset() {
    revert();
    setPending(false);
  }
  function open(title: string) {
    if (/\s/.test(value.trim())) {
      setError(true);
      field.current?.focus();
      return;
    }
    const pages = history?.pages.slice(0, history.index + 1) ?? [];
    pages.push(value.trim());
    setHistory({ title, pages, index: pages.length - 1 });
    reset();
    observe("open", value);
  }
  function visit(delta: number) {
    if (!history) return;
    setHistory({ ...history, index: history.index + delta });
    reset();
    observe("visit", history.pages[history.index + delta]!);
  }

  return (
    <AddressBar
      ref={field}
      label={copy.address}
      value={value}
      placeholder={copy.addressHint}
      isPending={pending}
      onValueChange={(text) => {
        setDraft(text);
        setError(false);
      }}
      onRevert={draft === undefined ? undefined : revert}
      error={error && copy.addressError}
      submitLabel={history ? copy.go : copy.openReader}
      onSubmit={() => open(history?.title ?? copy.reader)}
      {...(history
        ? {
            controls: {
              title: history.title,
              back: { label: copy.back, onClick: history.index > 0 ? () => visit(-1) : undefined },
              forward: {
                label: copy.forward,
                onClick: history.index + 1 < history.pages.length ? () => visit(1) : undefined,
              },
              reload: { label: copy.reload, onClick: () => visit(0) },
              stop: pending
                ? {
                    label: copy.stopLoading,
                    onClick: () => {
                      setPending(false);
                      observe("stop", value);
                    },
                  }
                : undefined,
              close: {
                label: copy.close,
                onClick: () => {
                  setHistory(undefined);
                  reset();
                  observe("close", value);
                },
              },
            },
          }
        : {
            alternate: {
              menuLabel: copy.otherTarget,
              label: copy.openPreview,
              detail: copy.previewDetail,
              onSelect: () => open(copy.preview),
            },
          })}
    />
  );
}
