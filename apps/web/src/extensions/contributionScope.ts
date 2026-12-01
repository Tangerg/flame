import {
  asyncDisposeSymbol,
  disposeSymbol,
  type ChildLifetime,
  type ContributionOperations,
  type LifetimeContext,
} from "dougong";
import { capturePlainRecord } from "dougong/advanced";
import { ExactSequence } from "@/foundation/exactSequence";
import { type Contribution } from "@/extensions/contracts";
import {
  type ExtensionContributionOptions,
  type ExtensionPoint,
} from "@/extensions/types/extensionPoint";

const mintedIds = new ExactSequence();
const contributionFields: ReadonlySet<string> = new Set(["id", "key"]);

function domainKey<T>(
  point: ExtensionPoint<T>,
  item: T,
  options: ExtensionContributionOptions | undefined,
): string {
  if (point.keying === "multi") return options?.id ?? `${point.id}#${mintedIds.issue()}`;
  const itemId =
    typeof item === "object" && item !== null && "id" in item && typeof item.id === "string"
      ? item.id
      : undefined;
  const key = options?.key ?? point.keyOf?.(item) ?? itemId;
  if (!key) throw new Error(`single extension point "${point.id}" requires a non-empty key`);
  return point.normalizeKey ? point.normalizeKey(key) : key;
}

interface ExtensionContribution<T> {
  update(value: T): void;
  [disposeSymbol](): void;
}

export class ContributionScope {
  constructor(
    readonly lifetime: LifetimeContext | ChildLifetime,
    private readonly operations: ContributionOperations,
    private readonly plugin: string,
  ) {}

  child(label: string): ContributionScope {
    return new ContributionScope(this.lifetime.child(label), this.operations, this.plugin);
  }

  add<T>(
    point: ExtensionPoint<T>,
    item: T,
    options?: ExtensionContributionOptions,
  ): ExtensionContribution<T> {
    const captured =
      options === undefined
        ? undefined
        : capturePlainRecord(options, "flame contribution options", {
            fields: contributionFields,
          });
    const key = domainKey(point, item, captured);
    const publish = (value: T): Contribution<T> => ({ key, plugin: this.plugin, item: value });
    const contribution = this.operations.add(point.token, key, publish(item), {
      lifetime: this.lifetime,
    });
    return {
      update: (value) => {
        if (point.keying === "single" && domainKey(point, value, captured) !== key)
          throw new Error(`extension contribution "${point.id}" cannot change its key`);
        contribution.update(publish(value));
      },
      [disposeSymbol]: () => contribution[disposeSymbol](),
    };
  }

  [asyncDisposeSymbol](): Promise<void> {
    if (asyncDisposeSymbol in this.lifetime) return this.lifetime[asyncDisposeSymbol]();
    return Promise.reject(new Error("the host owns the root contribution scope"));
  }
}
