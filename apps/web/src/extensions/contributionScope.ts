import {
  asyncDisposeSymbol,
  disposeSymbol,
  type CancellationSignal,
  type ContributionOperations,
  type LifetimeContext,
} from "dougong";
import { capturePlainRecord } from "dougong/advanced";
import { ExactSequence } from "@/foundation/exactSequence";
import type { ExtensionPoint } from "@/extensions/contracts";

interface ExtensionContributionOptions {
  readonly id?: string;
  readonly key?: string;
}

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

// Native consumers share the owner's whole lifetime. Dougong releases this
// one-way subscription when it delivers cancellation, including late binding.
export function lifetimeAbortSignal(owner: CancellationSignal): AbortSignal {
  const controller = new AbortController();
  owner.onAbort((reason) => controller.abort(reason));
  return controller.signal;
}

export class ContributionScope {
  #abortSignal?: AbortSignal;

  constructor(
    readonly lifetime: LifetimeContext,
    private readonly operations: ContributionOperations,
  ) {}

  get abortSignal(): AbortSignal {
    return this.#abortSignal ??= lifetimeAbortSignal(this.lifetime.signal);
  }

  readonly track = <P extends Promise<unknown>>(
    start: (signal: AbortSignal) => P,
    caller?: AbortSignal,
  ): P => {
    caller?.throwIfAborted();
    return this.lifetime.track(() =>
      start(caller ? AbortSignal.any([this.abortSignal, caller]) : this.abortSignal),
    );
  };

  child(label: string) {
    const child = this.lifetime.child(label);
    return Object.assign(new ContributionScope(child, this.operations), {
      [asyncDisposeSymbol]: () => child[asyncDisposeSymbol](),
    });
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
    const contribution = this.operations.add(point.token, key, item, this.lifetime);
    return {
      update: (value) => {
        if (point.keying === "single" && domainKey(point, value, captured) !== key)
          throw new Error(`extension contribution "${point.id}" cannot change its key`);
        contribution.update(value);
      },
      [disposeSymbol]: () => contribution[disposeSymbol](),
    };
  }
}
