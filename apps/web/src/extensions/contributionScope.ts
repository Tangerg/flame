import type { ChildLifetime, Contribution, ContributionOperations, LifetimeContext } from "dougong";
import { ExactSequence } from "@/foundation/exactSequence";
import type { ExtensionPoint } from "./contracts";

interface ExtensionContributionOptions {
  readonly id?: string;
  readonly key?: string;
}

const mintedIds = new ExactSequence();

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

export class ContributionScope<Owner extends LifetimeContext = LifetimeContext> {
  constructor(
    readonly lifetime: Owner,
    private readonly operations: ContributionOperations,
  ) {}

  within<Other extends LifetimeContext>(lifetime: Other): ContributionScope<Other> {
    return new ContributionScope(lifetime, this.operations);
  }

  child(label: string): ContributionScope<ChildLifetime> {
    return this.within(this.lifetime.child(label));
  }

  /**
   * Returns the promise of the operation itself, because a Runtime command carries its own retry.
   */
  readonly track = <P extends Promise<unknown>>(
    start: (signal: AbortSignal) => P,
    caller?: AbortSignal,
  ): P => {
    const { signal } = this.lifetime;
    const cancellation = caller ? AbortSignal.any([signal, caller]) : signal;
    cancellation.throwIfAborted();
    let work!: P;
    void this.lifetime.track(() => {
      work = start(cancellation);
      return Promise.allSettled([work]);
    });
    return work;
  };

  add<T>(
    point: ExtensionPoint<T>,
    item: T,
    options?: ExtensionContributionOptions,
  ): Contribution<T> {
    const key = domainKey(point, item, options);
    const { update, remove } = this.operations.add(point.token, key, item, this.lifetime);
    return {
      remove,
      update: (value) => {
        if (point.keying === "single" && domainKey(point, value, options) !== key) {
          throw new Error(`extension contribution "${point.id}" cannot change its key`);
        }
        update(value);
      },
    };
  }
}
