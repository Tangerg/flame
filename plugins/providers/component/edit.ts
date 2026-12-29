import type {
  Provider,
  UpdateProviderRequest,
} from "@flame/runtime-client/wire";

export interface ProviderFields {
  readonly apiKey: string;
  readonly baseUrl: string;
}

/** What keeps each field from being sent. */
interface Problems {
  apiKey?: "missing" | "retargeted";
  baseUrl?: "missing" | "invalid" | "suffix";
}

/** Undefined for text that is no address requests could go to. */
function parsedAddress(text: string): string | undefined {
  if (!/^https?:\/\//iu.test(text) || /[\s\\]/u.test(text)) return undefined;
  if (!URL.canParse(text)) return undefined;
  const { href, username, password } = new URL(text);
  return username || password || /[?#]/u.test(href)
    ? undefined
    : href.replace(/\/+$/u, "");
}

const canonical = (text: string) => parsedAddress(text) ?? text;

/** Changes to a connection, made to whatever its provider is by then. */
export class ProviderEdit {
  constructor(
    readonly provider: Provider,
    private readonly changes: Partial<ProviderFields> = {},
  ) {}

  /** A saved key is never shown again, so its field starts empty. */
  get fields(): ProviderFields {
    return {
      apiKey: this.changes.apiKey ?? "",
      baseUrl: this.changes.baseUrl ?? this.provider.baseUrl ?? "",
    };
  }

  get #entered(): ProviderFields {
    const { apiKey, baseUrl } = this.fields;
    return { apiKey: apiKey.trim(), baseUrl: baseUrl.trim() };
  }

  get #isRetargeted(): boolean {
    return (
      canonical(this.#entered.baseUrl) !==
      canonical(this.provider.baseUrl ?? "")
    );
  }

  /** Where requests go once the provider has added its own path. */
  get destination(): string | undefined {
    const address = parsedAddress(this.#entered.baseUrl);
    const { appendsPath = "" } = this.provider.profile?.endpointPolicy ?? {};
    return address && address + appendsPath;
  }

  get problems(): Problems {
    const { credential, connectionSource, profile } = this.provider;
    const { apiKey, baseUrl } = this.#entered;
    const problems: Problems = {};
    if (!apiKey) {
      const isRequired = profile?.credentialRequired === true;
      if (!credential.configured && isRequired) {
        problems.apiKey = "missing";
      }
      // A key stays with the address it was entered for.
      else if (
        credential.configured &&
        this.#isRetargeted &&
        (isRequired || connectionSource !== "launch")
      ) {
        problems.apiKey = "retargeted";
      }
    }
    const suffix = profile?.endpointPolicy?.requiredSuffix;
    if (!baseUrl) {
      if (profile?.endpoint === "required") problems.baseUrl = "missing";
    } else if (!this.destination) {
      problems.baseUrl = "invalid";
    } else if (suffix && !this.destination.endsWith(suffix)) {
      problems.baseUrl = "suffix";
    }
    return problems;
  }

  get isValid(): boolean {
    return Object.keys(this.problems).length === 0;
  }

  /** Undefined when nothing changes. */
  toUpdate(): UpdateProviderRequest | undefined {
    const { id, version, enabled, configured } = this.provider;
    const { apiKey, baseUrl } = this.#entered;
    const update: Partial<UpdateProviderRequest> = {};
    if (apiKey) update.credential = { op: "set", value: apiKey };
    if (this.#isRetargeted) update.baseUrl = baseUrl || null;
    // Connecting one that was turned off means to use it.
    if (!enabled && !configured) update.enabled = true;
    return Object.keys(update).length
      ? { provider: id, version, ...update }
      : undefined;
  }
}
