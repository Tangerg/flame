import type { ChildLifetime } from "dougong";
import { type ContributionScope } from "@/extensions/definePlugin";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { type LocaleSpec } from "@/features/i18n/public/types";
import { activeLocale, mountLocaleBundle, retireProvisionalLocale } from "@/lib/i18n/index";

interface LocaleSource {
  readonly key: string;
  readonly tag: string;
  readonly title: string;
  load(signal: AbortSignal): Promise<Record<string, string>>;
}

function contributeLocale(
  scope: ContributionScope,
  spec: Omit<LocaleSpec, "activate"> & {
    source: string;
    load(signal: AbortSignal): Promise<Record<string, string>>;
  },
): void {
  let activation: Promise<void> | undefined;
  const load = async (signal: AbortSignal) => {
    const dictionary = await spec.load(signal);
    signal.throwIfAborted();
    scope.lifetime.defer(mountLocaleBundle(spec.id, spec.source, dictionary));
  };
  const activate = async (): Promise<void> => {
    scope.lifetime.signal.throwIfAborted();
    activation ??= scope.lifetime.track(load).catch((error: unknown) => {
      activation = undefined;
      throw error;
    });
    return activation;
  };
  scope.add(LOCALE, { id: spec.id, label: spec.label, order: spec.order, activate });
  if (spec.id === activeLocale()) scope.lifetime.spawn(activate);
}

export function createLocaleReconciler(
  scope: ContributionScope,
  report: (error: Error) => void,
): (sources: readonly LocaleSource[], offered: ReadonlySet<string>) => Promise<void> {
  const current = new Map<string, { signature: string; lifetime: ChildLifetime }>();
  return async (sources, offered) => {
    const byTag = new Map<string, LocaleSource[]>();
    for (const source of sources) {
      const group = byTag.get(source.tag) ?? [];
      group.push(source);
      byTag.set(source.tag, group);
    }
    for (const [tag, resource] of current) {
      const signature = JSON.stringify((byTag.get(tag) ?? []).map((s) => s.key).sort());
      if (signature === resource.signature) continue;
      current.delete(tag);
      await resource.lifetime.dispose();
    }
    for (const [tag, group] of byTag) {
      if (scope.lifetime.signal.aborted) return;
      if (current.has(tag)) continue;
      const localeScope = scope.child(`locale:${tag}`);
      current.set(tag, {
        signature: JSON.stringify(group.map((source) => source.key).sort()),
        lifetime: localeScope.lifetime,
      });
      const source = group[0];
      if (tag === "en" || group.length !== 1 || !source) {
        report(
          new Error(
            `locale "${tag}" has conflicting sources: ${group.map((s) => s.key).join(", ")}`,
          ),
        );
        continue;
      }
      contributeLocale(localeScope, {
        id: tag,
        label: source.title,
        source: source.key,
        load: (signal) => source.load(signal),
      });
    }
    if (scope.lifetime.signal.aborted) return;
    retireProvisionalLocale(
      new Set([...offered].filter((tag) => (byTag.get(tag)?.length ?? 0) < 2)),
    );
  };
}
