import { Select, ListBox } from "@flame/ui";
import { useCallback, type ReactNode } from "react";
import { SkeletonText } from "@/ui/index";
import { useInstalledPlugins } from "@/features/plugins/context";
import { useLocale, useT, labelText, type Label } from "@/lib/i18n/index";
import { presentationTitle } from "@/lib/i18n/presentationTitle";
import type { PresentationKind } from "@/features/plugins/adapters/presentationPreferences";

interface Renderer {
  id: string;
  title: Label;
  localizedTitles?: Readonly<Record<string, string>>;
}

type RendererKind = Exclude<PresentationKind, "effect">;

export function resolveRenderer<T extends Renderer>(
  candidates: readonly T[],
  preferred: string | null,
): T | undefined {
  if (preferred !== null) return candidates.find(({ id }) => id === preferred);
  return candidates.length === 1 ? candidates[0] : undefined;
}

export function useRendererChoice<T extends Renderer>(
  kind: RendererKind,
  target: string | undefined,
  candidates: readonly T[],
) {
  const { presentationPreferences } = useInstalledPlugins();
  const { read, choose } = presentationPreferences.useChoices(kind);
  if (target === undefined) return { renderer: undefined, control: null };
  const preferred = read(target);
  return {
    renderer: resolveRenderer(candidates, preferred),
    control:
      candidates.length > 1 ||
      (preferred !== null && !candidates.some(({ id }) => id === preferred)) ? (
        <RendererPicker
          candidates={candidates}
          preferred={preferred}
          choose={(id) => choose(target, id)}
        />
      ) : undefined,
  };
}

export function RendererFallback({ children }: { children: ReactNode }) {
  const packages = useInstalledPlugins();
  const operations = packages.useOperations();
  const settlement = packages.useSettlement();
  const t = useT();
  // Until the registry settles, an empty choice does not mean the renderer is missing.
  if (operations && !settlement) return <SkeletonText label={t("packages.module.loading")} />;
  return children;
}

export function useRendererResolver(kind: RendererKind) {
  const { presentationPreferences } = useInstalledPlugins();
  const { read } = presentationPreferences.useChoices(kind);
  return useCallback(
    <T extends Renderer>(target: string, candidates: readonly T[]) =>
      resolveRenderer(candidates, read(target)),
    [read],
  );
}

export function useRendererTitle() {
  const locale = useLocale();
  return (renderer: Renderer) =>
    presentationTitle(labelText(renderer.title), renderer.localizedTitles, locale);
}

function RendererPicker({
  candidates,
  preferred,
  choose,
}: {
  candidates: readonly Renderer[];
  preferred: string | null;
  choose: (id: string | null) => void;
}) {
  const t = useT();
  const titleFor = useRendererTitle();
  const automatic = "";
  const titles = candidates.map((renderer) => ({ id: renderer.id, text: titleFor(renderer) }));
  const options = [
    { value: automatic, label: t("renderer.automatic") },
    ...titles.map(({ id, text }) => {
      const ambiguous = titles.some((other) => other.id !== id && other.text === text);
      return { value: id, label: ambiguous ? text + " · " + id : text };
    }),
  ];
  if (preferred && !candidates.some(({ id }) => id === preferred))
    options.push({ value: preferred, label: t("renderer.unavailable") });
  return (
    <Select
      value={preferred ?? automatic}
      onValueChange={(value) => choose(value || null)}
      items={options}
    >
      <Select.Trigger aria-label={t("renderer.choose")}>
        <Select.Value />
        <Select.Indicator />
      </Select.Trigger>
      <Select.Popover>
        <ListBox>
          {(option) => (
            <ListBox.Item id={option.value} textValue={option.label} disabled={option.disabled}>
              {option.label}
              <ListBox.ItemIndicator />
            </ListBox.Item>
          )}
        </ListBox>
      </Select.Popover>
    </Select>
  );
}
