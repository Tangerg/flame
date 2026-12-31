import type { OpenSyntax, SyntaxPart, SyntaxReading } from "@flame/ui";
import { frame } from "motion";
import { bundledLanguages, type BundledLanguage } from "shiki/langs";
import type { SyntaxAnswer, SyntaxRequest } from "./syntax.worker";

type Lines = readonly (readonly SyntaxPart[])[];

const LONGEST_SOURCE = 100_000;
const KEPT_CHARACTERS = 1_000_000;
const nothing: Lines = [];

/** What was read last in a language. Code that comes back into view has its colors at once. */
class KeptLines {
  readonly #lines = new Map<string, Lines>();
  #characters = 0;

  of(source: string): Lines | undefined {
    return this.#lines.get(source);
  }

  keep(source: string, lines: Lines): void {
    this.drop(source);
    this.#lines.set(source, lines);
    this.#characters += source.length;
    for (const oldest of this.#lines.keys()) {
      if (this.#characters <= KEPT_CHARACTERS) break;
      this.drop(oldest);
    }
  }

  drop(source: string): void {
    if (this.#lines.delete(source)) this.#characters -= source.length;
  }
}

/** Takes one source to the worker, piece by piece. */
interface Channel {
  send(text: string, starts: boolean): void;
  close(): void;
}

type OpenChannel = (take: (answer: SyntaxAnswer) => void) => Channel;

class Reading implements SyntaxReading {
  readonly #kept: KeptLines;
  readonly #open: OpenChannel;
  readonly #listeners = new Set<() => void>();
  #channel?: Channel;
  // The lines of the source that was read last.
  #source = "";
  #lines = nothing;
  // The worker reads one source at a time, and then the newest.
  #sent = "";
  #newest = "";
  #isWaiting = false;

  constructor(kept: KeptLines, open: OpenChannel) {
    this.#kept = kept;
    this.#open = open;
  }

  linesOf(source: string): Lines {
    return this.#kept.of(source) ?? (source.startsWith(this.#source) ? this.#lines : nothing);
  }

  subscribe(changed: () => void): () => void {
    this.#listeners.add(changed);
    return () => this.#listeners.delete(changed);
  }

  read(source: string): void {
    if (source === this.#source || source.length > LONGEST_SOURCE) return;
    const kept = this.#kept.of(source);
    if (kept) {
      this.close();
      this.#source = source;
      this.#lines = kept;
      return;
    }
    this.#newest = source;
    if (!this.#isWaiting) this.#send();
  }

  close(): void {
    this.#channel?.close();
    this.#channel = undefined;
    this.#sent = "";
    this.#isWaiting = false;
  }

  #send(): void {
    this.#channel ??= this.#open((answer) => this.#take(answer));
    const goesOn = this.#sent !== "" && this.#newest.startsWith(this.#sent);
    this.#channel.send(goesOn ? this.#newest.slice(this.#sent.length) : this.#newest, !goesOn);
    this.#sent = this.#newest;
    this.#isWaiting = true;
  }

  #take({ first, lines }: SyntaxAnswer): void {
    // The source has grown. Nobody asks for the shorter one again.
    if (this.#sent.startsWith(this.#source)) this.#kept.drop(this.#source);
    this.#source = this.#sent;
    this.#lines = [...this.#lines.slice(0, first), ...lines];
    this.#kept.keep(this.#source, this.#lines);
    this.#isWaiting = false;
    if (this.#newest !== this.#sent) this.#send();
    // The colors are drawn together with the words of the next frame.
    frame.setup(this.#publish);
  }

  readonly #publish = () => {
    for (const changed of this.#listeners) {
      changed();
    }
  };
}

/** Reads the syntax of code in a worker, which starts with the first source. */
export class SyntaxWorker {
  readonly #kept = new Map<string, KeptLines>();
  readonly #learned = new Map<string, Promise<Worker | undefined>>();
  readonly #takers = new Map<number, (answer: SyntaxAnswer) => void>();
  #worker?: Promise<Worker>;
  #count = 0;

  readonly open: OpenSyntax = (language) => {
    // A fence can name anything.
    if (!Object.hasOwn(bundledLanguages, language)) return undefined;
    let kept = this.#kept.get(language);
    if (!kept) {
      kept = new KeptLines();
      this.#kept.set(language, kept);
    }
    return new Reading(kept, (take) => this.#channel(language, take));
  };

  close(): void {
    void this.#worker?.then((worker) => worker.terminate());
    this.#worker = undefined;
    this.#learned.clear();
  }

  #channel(language: string, take: (answer: SyntaxAnswer) => void): Channel {
    let learned = this.#learned.get(language);
    if (!learned) {
      learned = this.#learn(language);
      this.#learned.set(language, learned);
    }
    const id = ++this.#count;
    this.#takers.set(id, take);
    const post = (request: SyntaxRequest) =>
      void learned.then((worker) => worker?.postMessage(request));
    return {
      send: (text, starts) => post({ type: "read", id, language, starts, text }),
      close: () => {
        this.#takers.delete(id);
        post({ type: "forget", id });
      },
    };
  }

  /** The worker, once it knows the grammar. Without it the code stays plain. */
  async #learn(language: string): Promise<Worker | undefined> {
    try {
      this.#worker ??= this.#start();
      const [worker, { default: grammar }] = await Promise.all([
        this.#worker,
        bundledLanguages[language as BundledLanguage](),
      ]);
      worker.postMessage({ type: "learn", grammar } satisfies SyntaxRequest);
      return worker;
    } catch (error) {
      console.error("[code] grammar failed to load:", language, error);
      return undefined;
    }
  }

  async #start(): Promise<Worker> {
    const { default: Syntax } = await import("./syntax.worker?worker&inline");
    const worker = new Syntax();
    worker.onmessage = ({ data }: MessageEvent<SyntaxAnswer>) => this.#takers.get(data.id)?.(data);
    return worker;
  }
}
