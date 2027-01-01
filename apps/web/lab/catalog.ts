import { businessStories } from "./businessCatalog";
import { foundationStories } from "./foundationCatalog";
import {
  localize,
  onShelf,
  type LabLocale,
  type LabShelf,
  type LabStory,
  type LabText,
  type LabVariant,
} from "./story";

const IDENTIFIER = /^[a-z][a-z0-9-]*$/;

export interface StoryGroup {
  readonly title: LabText;
  readonly stories: readonly LabStory[];
}

export interface StoryMatch {
  readonly story: LabStory;
  /** Set when the words describe this variant rather than the story itself. */
  readonly variant?: LabVariant;
}

export class StoryCatalog {
  readonly #stories: readonly LabStory[];

  constructor(stories: readonly LabStory[]) {
    const ids = new Set<string>();
    for (const story of stories) {
      if (!IDENTIFIER.test(story.id) || ids.has(story.id)) {
        throw new Error(`Invalid or duplicate story: ${story.id}`);
      }
      ids.add(story.id);
      const variants = new Set<string>();
      for (const { id } of story.variants) {
        if (!IDENTIFIER.test(id) || variants.has(id)) {
          throw new Error(`Invalid or duplicate variant: ${story.id}#${id}`);
        }
        variants.add(id);
      }
      if (!/^[\w.-]+(?:\/[\w.-]+)+$/.test(story.source) || story.source.includes("..")) {
        throw new Error(`Invalid source path: ${story.id}`);
      }
    }
    this.#stories = stories;
  }

  find(id: string): LabStory | undefined {
    return this.#stories.find((story) => story.id === id);
  }

  list(shelf: LabShelf): readonly LabStory[] {
    return this.#stories.filter((story) => onShelf(story, shelf));
  }

  groups(shelf: LabShelf): readonly StoryGroup[] {
    const groups = new Map<string, { title: LabText; stories: LabStory[] }>();
    for (const story of this.list(shelf)) {
      const group = groups.get(story.group.en);
      if (group) {
        group.stories.push(story);
      } else {
        groups.set(story.group.en, { title: story.group, stories: [story] });
      }
    }
    return [...groups.values()];
  }

  search(query: string, locale: LabLocale): readonly StoryMatch[] {
    const term = query.trim().toLocaleLowerCase(locale);
    const words = term.split(/\s+/);
    const exact: StoryMatch[] = [];
    const named: StoryMatch[] = [];
    const described: StoryMatch[] = [];
    for (const story of this.#stories) {
      const names = [story.id, story.title.en, localize(story.title, locale)].map((name) =>
        name.toLocaleLowerCase(locale),
      );
      if (names.includes(term)) {
        exact.push({ story });
        continue;
      }
      if (words.every((word) => names.some((name) => name.includes(word)))) {
        named.push({ story });
        continue;
      }
      const text = [
        ...names,
        story.source,
        localize(story.group, locale),
        localize(story.summary, locale),
      ]
        .join(" ")
        .toLocaleLowerCase(locale);
      const rest = words.filter((word) => !text.includes(word));
      if (!rest.length) {
        described.push({ story });
        continue;
      }
      const variant = story.variants.find(({ id, title }) => {
        const label = `${id} ${localize(title, locale)}`.toLocaleLowerCase(locale);
        return rest.every((word) => label.includes(word));
      });
      if (variant) described.push({ story, variant });
    }
    return [...exact, ...named, ...described];
  }
}

export const catalog = new StoryCatalog([...foundationStories, ...businessStories]);
