import type {
  BackendState,
  BackendStatus,
  CatalogEntry,
  ChooseRoleRequest,
  ConfigurePluginRequest,
  Resolved,
  InstallPluginRequest,
  PackageSource,
  PluginBackend,
  PluginClientComponent,
  PluginComposition,
  PluginInput,
  PluginInputState,
  PluginInstallation,
  PluginLabel,
  PluginSkill,
  Release,
  ReleaseID,
  RestartBackendRequest,
  Role,
  SecretEdit,
  SelectPluginRequest,
  SetPluginEnablementRequest,
  SetPluginManagementRequest,
  Source,
  StagePluginRequest,
  SetPluginReleaseTrackingRequest,
  UninstallPluginRequest,
} from "@flame/runtime-client/wire";
import { visualPackage } from "./componentSnapshots";
import { VisualLostReply, VisualRefusal } from "./visualRefusal";

// "plain" has only what comes with Flame. The next three are what the first
// command meets: another window was quicker, the connection closes before the
// answer, or the Runtime refuses. The others are about the reads.
const VISUAL_PLUGIN_STATES = [
  "plain",
  "changed",
  "lost",
  "refused",
  "empty",
  "unread",
  "catalog-lost",
] as const;
export type VisualPluginState = (typeof VISUAL_PLUGIN_STATES)[number];

export const isVisualPluginState = (value: string | null): value is VisualPluginState =>
  VISUAL_PLUGIN_STATES.includes(value as VisualPluginState);

interface Manifest extends Partial<PluginLabel> {
  readonly name: string;
  readonly version: string;
  readonly description: string;
}

const labelled = (name: string, declared: Partial<PluginLabel>): PluginLabel => ({
  title: declared.title ?? name,
  description: declared.description ?? "",
  localizedTitles: declared.localizedTitles ?? {},
  localizedDescriptions: declared.localizedDescriptions ?? {},
});

interface Contract {
  readonly composition: PluginComposition;
  readonly reference: string;
  readonly scope: string;
}

interface Declaration extends Partial<PluginLabel>, Partial<Pick<Release, "themes" | "locales">> {
  readonly backend?: Pick<PluginBackend, "runtime" | "entry"> & Partial<PluginBackend>;
  readonly inputs?: readonly (Omit<PluginInput, keyof PluginLabel> & Partial<PluginLabel>)[];
  readonly contributions?: readonly {
    id: string;
    contract: string;
    requires?: readonly { id: string; contract: string; optional?: boolean }[];
  }[];
  readonly components?: readonly (Pick<PluginClientComponent, "id" | "title" | "placement"> &
    Partial<Pick<PluginClientComponent, "localizedTitles">>)[];
}

const manifests = import.meta.glob<Manifest>("../../../../plugins/*/package/plugin.json", {
  import: "default",
});
const declarations = import.meta.glob<Declaration>(
  "../../../../plugins/*/package/io.github.tangerg.flame/declaration.json",
  { import: "default" },
);
const contracts = import.meta.glob<Contract>(
  "../../../../plugins/*/package/io.github.tangerg.flame/**/*.generated.json",
  { import: "default" },
);

/** A digest that is as long as a real one and tells its owner apart. */
const digestOf = (text: string) => {
  let hash = 0x811c9dc5;
  const words = Array.from({ length: 8 }, (_, index) => {
    for (const letter of `${index}${text}`) {
      hash = Math.imul(hash ^ letter.codePointAt(0)!, 0x01000193) >>> 0;
    }
    return hash.toString(16).padStart(8, "0");
  });
  return words.join("");
};

const installationID = (name: string) =>
  digestOf(name)
    .slice(0, 32)
    .replace(/^(.{8})(.{4}).(.{3}).(.{3})(.{12})$/, "$1-$2-4$3-8$4-$5");

type Declared = Partial<Omit<Release, "summary" | "installationId" | "release">>;

function release(id: string, manifest: Manifest, declared: Declared, isolated = false): Release {
  const digest = digestOf(`${manifest.name}@${manifest.version}`);
  const { release: base } = visualPackage(id, manifest.name, digest, declared);
  const { name, version: packageVersion } = manifest;
  const summary = { ...labelled(name, manifest), digest, name, packageVersion, isolated };
  return { ...base, ...declared, summary };
}

const component = (
  id: string,
  title: string,
  placement: PluginClientComponent["placement"],
): PluginClientComponent => ({
  id,
  title,
  placement,
  scope: "client",
  entry: "components/component.js",
  export: "Component",
  inlineResult: false,
  localizedTitles: {},
  resources: [],
});

const program = (name: string): PluginBackend => ({
  args: [],
  onDemand: false,
  runtime: "native",
  entry: `bin/${name}`,
});

const input = (
  id: string,
  secret: boolean,
  required: boolean,
  label: Partial<PluginLabel> = {},
): PluginInput => ({
  ...labelled(id, label),
  id,
  key: id.replaceAll("-", "_").toUpperCase(),
  secret,
  required,
});

const skill = (name: string, description: string): PluginSkill => ({ name, description });

const RELEASE_NOTES: Manifest = {
  name: "acme.release-notes",
  title: "Release notes",
  version: "1.4.0",
  description: "Drafts release notes from the pull requests that were merged since the last tag.",
};
const TRANSLATIONS: Manifest = {
  name: "acme.translations",
  title: "Team glossary",
  version: "0.9.2",
  description: "Looks up approved wordings in the team's glossary before the agent translates.",
};
const DATABASE: Manifest = {
  name: "northwind-database",
  version: "3.1.0",
  description: "Answers questions about the Northwind database through read-only queries.",
};
const STANDUP: Manifest = {
  name: "acme.standup",
  title: "Morning note",
  version: "1.1.0",
  description: "Collects what changed since yesterday into a note for the morning.",
};
const PALETTE: Manifest = {
  name: "studio-palettes",
  title: "Studio palettes",
  version: "1.0.0",
  description: "Two quiet palettes.",
};

const RELEASES: Record<string, readonly (readonly [Manifest, Declared])[]> = {
  [RELEASE_NOTES.name]: [
    [
      RELEASE_NOTES,
      {
        components: [component("notes", "Release notes", "workspaceView")],
        backend: program("notes"),
        inputs: [input("repository-token", true, true)],
        skills: [skill("release-notes", "Write release notes the way this team does.")],
      },
    ],
    [
      { ...RELEASE_NOTES, version: "2.0.0" },
      {
        components: [
          component("notes", "Release notes", "workspaceView"),
          component("history", "Release history", "projectView"),
        ],
        backend: program("notes"),
        inputs: [input("repository-token", true, true), input("tracker-url", false, true)],
        skills: [
          skill("release-notes", "Write release notes the way this team does."),
          skill("changelog", "Keep CHANGELOG.md in step with the release notes."),
        ],
      },
    ],
  ],
  [TRANSLATIONS.name]: [
    [
      TRANSLATIONS,
      {
        backend: program("glossary"),
        inputs: [
          input("glossary-url", false, true, {
            title: "Glossary address",
            description: "Where the team keeps its approved wordings.",
          }),
          input("glossary-token", true, true, { title: "Access token" }),
          input("timeout-seconds", false, false),
        ],
      },
    ],
  ],
  [DATABASE.name]: [[DATABASE, { backend: program("database") }]],
  // Offered, and not installed.
  [STANDUP.name]: [
    [STANDUP, { backend: program("standup"), inputs: [input("channel", false, true)] }],
  ],
  [PALETTE.name]: [
    [
      PALETTE,
      {
        omissions: {
          fields: ["keywordsLocalized"],
          skills: [{ name: "palettes", reason: "a Skill has a description" }],
        },
        themes: [
          {
            id: "mist",
            title: "Mist",
            scheme: "light",
            colors: { background: "#f6f7f8", foreground: "#1c2024", accent: "#3a6ea5" },
          },
        ],
      },
    ],
  ],
};

const COMMUNITY = "community";
const DISTRIBUTION = "distribution";
const UPLOADED: Manifest = {
  name: "uploaded-plugin",
  version: "0.1.0",
  description: "Came from a file.",
};

async function shippedReleases(): Promise<Release[]> {
  return Promise.all(
    Object.entries(declarations).map(async ([path, read]) => {
      const root = path.slice(0, path.lastIndexOf("/io.github.tangerg.flame/"));
      const [manifest, declaration] = await Promise.all([
        manifests[`${root}/plugin.json`]!(),
        read(),
      ]);
      const id = installationID(manifest.name);
      const digest = digestOf(`${manifest.name}@${manifest.version}`);
      const {
        backend,
        components = [],
        contributions = [],
        inputs = [],
        locales = [],
        themes = [],
      } = declaration;
      const { title, localizedTitles, localizedDescriptions } = declaration;
      const labelledManifest = { ...manifest, title, localizedTitles, localizedDescriptions };
      return release(id, labelledManifest, {
        themes,
        locales: locales.map(({ tag, title }) => ({ tag, title })),
        backend: backend && { args: [], onDemand: false, ...backend },
        inputs: inputs.map((declared) => ({ ...declared, ...labelled(declared.id, declared) })),
        components: components.map((declared) => ({
          ...component(declared.id, declared.title, declared.placement),
          localizedTitles: declared.localizedTitles ?? {},
        })),
        contributions: await Promise.all(
          contributions.map(async ({ id: contributionId, contract, requires }) => {
            const { composition, reference, scope } = await contracts[`${root}/${contract}`]!();
            return {
              id: contributionId,
              composition,
              scope,
              operations: [],
              background: false,
              requirements: (requires ?? []).map(({ id: requirement, optional = false }) => ({
                id: requirement,
                contract: "flame.research-artifact.v1",
                optional,
              })),
              roles: composition === "selection" ? [reference] : [],
              source: {
                installationId: id,
                release: digest,
                contributionId,
                contract: reference,
                contractDigest: digestOf(reference),
              },
            };
          }),
        ),
      });
    }),
  );
}

const isSame = (a: Source, b: Source) =>
  a.installationId === b.installationId && a.contributionId === b.contributionId;

type VisualPluginTopic = "plugins" | "bindings" | "backends";

export class VisualPlugins {
  #mishap: "changed" | "lost" | "refused" | undefined;
  #installations = new Map<string, PluginInstallation>();
  #releases = new Map<string, Release>();
  #choices = new Map<string, { version: number; selected: Source | null }>();
  // The programs of which there is something to tell.
  #backends = new Map<string, BackendState>();
  #ready: Promise<void> | undefined;

  constructor(
    private readonly state: VisualPluginState | undefined,
    private readonly changed: (topic: VisualPluginTopic) => void,
  ) {
    if (state === "changed" || state === "lost" || state === "refused") this.#mishap = state;
  }

  async list() {
    await this.#load();
    if (this.state === "unread") {
      throw new VisualRefusal("internal", "The recorded plugins could not be read.");
    }
    return { items: [...this.#installations.values()].sort((a, b) => (a.id < b.id ? -1 : 1)) };
  }

  async backends(): Promise<{ items: BackendStatus[] }> {
    await this.#load();
    return {
      items: [...this.#installations.values()].flatMap(({ enabled, id, selected }) => {
        const { backend } = this.#releases.get(selected.digest)!;
        if (!enabled || !backend) return [];
        const state = this.#backends.get(id) ?? (backend.onDemand ? "idle" : "running");
        return [{ installationId: id, state }];
      }),
    };
  }

  async restartBackend({ installationId }: RestartBackendRequest) {
    await this.#load();
    return this.#command("backends", (): BackendStatus => {
      this.#backends.set(installationId, "starting");
      setTimeout(() => {
        this.#backends.delete(installationId);
        this.changed("backends");
      }, 900);
      return { installationId, state: "starting" };
    });
  }

  async release({ installationId, release: digest }: ReleaseID) {
    await this.#load();
    const found = this.#releases.get(digest);
    if (!found) throw new VisualRefusal("not_found", "release not found");
    return { ...found, installationId };
  }

  async catalog(): Promise<{ items: CatalogEntry[] }> {
    await this.#load();
    if (this.state === "catalog-lost") {
      throw new VisualRefusal("catalog_unavailable", "catalog community: connection refused");
    }
    return {
      items: Array.from(this.#releases.values(), ({ summary }) => {
        const catalogId = summary.name in RELEASES ? COMMUNITY : DISTRIBUTION;
        const { name, packageVersion: version, digest: sha256 } = summary;
        const label = labelled(name, summary);
        return { ...label, catalogId, entryId: name, name, version, sha256 };
      }),
    };
  }

  async install({ source, isolated = false }: InstallPluginRequest) {
    await this.#load();
    return this.#command("plugins", () => {
      if (source.kind === "upload") {
        this.#keep(release(installationID(UPLOADED.name), UPLOADED, { backend: program("tool") }));
      }
      const found = this.#sourced(source);
      if (isolated && found.components.length + found.skills.length + found.inputs.length > 0) {
        throw new VisualRefusal(
          "package_invalid",
          "isolated plugins declare exactly one native backend and nothing else",
          true,
        );
      }
      const { name } = found.summary;
      const taken = [...this.#installations.values()].some(
        ({ selected }) => selected.name === name,
      );
      const id = installationID(taken ? `${name} ${this.#installations.size}` : name);
      return this.#put({
        ...visualPackage(id, name, found.release, {}).installation,
        selected: { ...found.summary, isolated },
        source,
        enabled: false,
        presentation: "withheld",
        inputs: unset(found),
      });
    });
  }

  setEnabled({ enabled, ...target }: SetPluginEnablementRequest) {
    return this.#change(target, (before) => {
      const { inputs } = this.#releases.get(before.selected.digest)!;
      const isIncomplete = inputs.some(
        ({ id, required }) => required && before.inputs[id]?.state === "unset",
      );
      if (enabled && isIncomplete) {
        throw new VisualRefusal("config_invalid", "a required input has no value", true);
      }
      return { ...before, enabled };
    });
  }

  configure({ inputs = {}, skills = {}, ...target }: ConfigurePluginRequest) {
    return this.#change(target, (before) => {
      const { inputs: declared } = this.#releases.get(before.selected.digest)!;
      const answered = ([id, edit]: [string, SecretEdit]): [string, PluginInputState] => {
        if (edit.op === "clear") return [id, { state: "unset" }];
        const isSecret = declared.find((entry) => entry.id === id)?.secret;
        if (isSecret || edit.op === "reference") return [id, { state: "configured" }];
        return [id, { state: "value", value: edit.value }];
      };
      return {
        ...before,
        inputs: { ...before.inputs, ...Object.fromEntries(Object.entries(inputs).map(answered)) },
        disabledSkills: [
          ...before.disabledSkills.filter((name) => !(name in skills)),
          ...Object.keys(skills).filter((name) => !skills[name]),
        ],
      };
    });
  }

  stage({ source, ...target }: StagePluginRequest) {
    return this.#change(target, (before) => {
      const { summary } = this.#sourced(source);
      if (summary.name !== before.selected.name) {
        throw new VisualRefusal(
          "package_invalid",
          `package name ${summary.name} does not match ${before.selected.name}`,
          true,
        );
      }
      return { ...before, staged: summary };
    });
  }

  select({ release: digest, ...target }: SelectPluginRequest) {
    return this.#change(target, ({ staged, ...before }) => {
      if (digest === before.selected.digest) return before;
      if (staged?.digest !== digest) {
        throw new VisualRefusal("not_found", "release not found", true);
      }
      const next = this.#releases.get(digest)!;
      const kept = next.inputs.map(({ id, secret }): [string, PluginInputState] => [
        id,
        (!secret && before.inputs[id]) || { state: "unset" },
      ]);
      return { ...before, selected: staged, inputs: Object.fromEntries(kept) };
    });
  }

  track({ catalogId, ...target }: SetPluginReleaseTrackingRequest) {
    return this.#change(target, ({ followCatalogId: _, ...before }) => ({
      ...before,
      ...(catalogId && { followCatalogId: catalogId }),
    }));
  }

  setManagement({ management, ...target }: SetPluginManagementRequest) {
    return this.#change(target, (before) => ({ ...before, management }));
  }

  async uninstall({ installationId, version }: UninstallPluginRequest) {
    await this.#load();
    return this.#command("plugins", () => {
      const before = this.#current(installationId, version);
      if (before.enabled) {
        throw new VisualRefusal("plugin_in_use", "plugin must be disabled first", true);
      }
      this.#installations.delete(installationId);
      return { id: installationId, removedAt: new Date().toISOString() };
    });
  }

  async roles(): Promise<{ items: Role[] }> {
    await this.#load();
    return { items: this.#roles() };
  }

  async choose({ role, version, selected }: ChooseRoleRequest) {
    await this.#load();
    return this.#command("bindings", () => {
      const before = this.#choices.get(role)!;
      if (String(before.version) !== version) {
        throw new VisualRefusal("version_conflict", "role was changed", true);
      }
      this.#choices.set(role, { version: before.version + 1, selected });
      return this.#roles().find((row) => row.role === role);
    });
  }

  async requirements(owner: Source): Promise<Resolved> {
    await this.#load();
    const { contributions } = this.#releases.get(owner.release)!;
    const { requirements } = contributions.find(({ id }) => id === owner.contributionId)!;
    return {
      bindings: [],
      ready: true,
      version: owner.release,
      requirements: requirements.map(({ id }) => ({ id, state: "optionalEmpty", bindings: [] })),
    };
  }

  #roles(): Role[] {
    const offered = [...this.#installations.values()].flatMap(({ enabled, selected, id }) =>
      this.#releases
        .get(selected.digest)!
        .contributions.flatMap(({ roles, source }) =>
          roles.map((role) => ({ role, enabled, source: { ...source, installationId: id } })),
        ),
    );
    return Array.from(this.#choices, ([role, { version, selected }]) => {
      const mine = offered.filter((row) => row.role === role);
      const holder = selected && mine.find(({ source }) => isSame(source, selected));
      const availability = !selected
        ? "unselected"
        : !holder
          ? "missing"
          : holder.enabled
            ? "available"
            : "disabled";
      return {
        role,
        version: String(version),
        availability,
        choice: selected && {
          installationId: selected.installationId,
          contributionId: selected.contributionId,
          contractDigest: selected.contractDigest,
        },
        resolved: availability === "available" ? selected : null,
        candidates: mine.filter((row) => row.enabled).map(({ source }) => source),
      };
    });
  }

  #load(): Promise<void> {
    return (this.#ready ??= this.#read());
  }

  async #read(): Promise<void> {
    if (this.state === "empty") return;
    for (const shipped of await shippedReleases()) {
      this.#keep(shipped);
      const { digest, name } = shipped.summary;
      this.#installations.set(shipped.installationId, {
        ...visualPackage(shipped.installationId, name, digest, {}).installation,
        source: { kind: "catalog", catalogId: DISTRIBUTION, entryId: name, sha256: digest },
        selected: shipped.summary,
        management: "distribution",
        distributionDigest: digest,
        // The Lab brings the views it shows itself.
        presentation: "withheld",
        inputs: unset(shipped),
      });
      for (const { roles, source } of shipped.contributions) {
        for (const role of roles) {
          if (!this.#choices.has(role)) this.#choices.set(role, { version: 1, selected: source });
        }
      }
    }
    if (this.state === "plain") return;
    for (const rows of Object.values(RELEASES)) {
      for (const [manifest, declared] of rows) {
        this.#keep(release(installationID(manifest.name), manifest, declared));
      }
    }
    this.#own(RELEASE_NOTES, {
      followCatalogId: COMMUNITY,
      presentation: "admitted",
      inputs: { "repository-token": { state: "configured" } },
      staged: this.#sourced({
        kind: "catalog",
        catalogId: COMMUNITY,
        entryId: RELEASE_NOTES.name,
        sha256: digestOf(`${RELEASE_NOTES.name}@2.0.0`),
      }).summary,
    });
    this.#own(TRANSLATIONS, {
      enabled: false,
      source: { kind: "upload", ref: "visual", sha256: digestOf(TRANSLATIONS.name) },
    });
    this.#own(DATABASE, {});
    this.#backends.set(installationID(DATABASE.name), "failed");
    this.#own(PALETTE, {});
  }

  #own({ name, version }: Manifest, facts: Partial<PluginInstallation>): void {
    const digest = digestOf(`${name}@${version}`);
    const found = this.#releases.get(digest)!;
    this.#installations.set(found.installationId, {
      ...visualPackage(found.installationId, name, digest, {}).installation,
      source: { kind: "catalog", catalogId: COMMUNITY, entryId: name, sha256: digest },
      selected: found.summary,
      presentation: "withheld",
      inputs: unset(found),
      ...facts,
    });
  }

  #keep(entry: Release): void {
    this.#releases.set(entry.release, entry);
  }

  #sourced(source: PackageSource): Release {
    const digest =
      source.kind === "catalog" ? source.sha256 : digestOf(`${UPLOADED.name}@${UPLOADED.version}`);
    const found = this.#releases.get(digest);
    if (!found) throw new VisualRefusal("not_found", "catalog entry not found", true);
    return found;
  }

  #put(installation: PluginInstallation): PluginInstallation {
    this.#installations.set(installation.id, installation);
    return installation;
  }

  #current(id: string, version: string): PluginInstallation {
    const before = this.#installations.get(id);
    if (!before) throw new VisualRefusal("not_found", "plugin not found", true);
    if (before.version !== version) {
      throw new VisualRefusal("version_conflict", "plugin was changed", true);
    }
    return before;
  }

  async #change(
    { installationId, version }: { installationId: string; version: string },
    next: (before: PluginInstallation) => PluginInstallation,
  ) {
    await this.#load();
    return this.#command("plugins", () => {
      const after = next(this.#current(installationId, version));
      return this.#put({ ...after, version: String(Number(version) + 1) });
    });
  }

  async #command<T>(topic: VisualPluginTopic, apply: () => T): Promise<T> {
    await new Promise((resolve) => setTimeout(resolve, 400));
    const mishap = this.#mishap;
    this.#mishap = undefined;
    if (mishap === "changed") {
      for (const before of this.#installations.values()) {
        this.#put({ ...before, version: String(Number(before.version) + 1) });
      }
      for (const choice of this.#choices.values()) {
        choice.version += 1;
      }
    }
    try {
      if (mishap === "refused") {
        throw new VisualRefusal("plugin_in_use", "plugin has unresolved effects", true);
      }
      const value = apply();
      if (mishap === "lost") throw new VisualLostReply(value);
      return value;
    } finally {
      this.changed(topic);
    }
  }
}

function unset({ inputs }: Release): Record<string, PluginInputState> {
  return Object.fromEntries(inputs.map(({ id }) => [id, { state: "unset" }]));
}
