import { foundationStories } from "./foundationCatalog";
import { businessStories } from "./businessCatalog";
import {
  localize,
  matchesLevel,
  type LabLevel,
  type LabLocale,
  type LabPanel,
  type LabStory,
  type LabVariant,
} from "./story";

const IDENTIFIER = /^[a-z][a-z0-9-]*$/;

function ownVariants<V extends LabVariant>(
  variants: readonly [V, ...V[]],
  copy: (variant: V) => V,
): readonly [V, ...V[]] {
  const owned: [V, ...V[]] = [copy(variants[0]), ...variants.slice(1).map(copy)];
  return Object.freeze(owned);
}

function ownStory(story: LabStory): LabStory {
  const description = {
    title: Object.freeze({ ...story.title }),
    summary: Object.freeze({ ...story.summary }),
    group: Object.freeze({ ...story.group }),
  };
  if (story.kind === "fixture") {
    return Object.freeze({
      ...story,
      ...description,
      variants: ownVariants(story.variants, (variant) =>
        Object.freeze({
          ...variant,
          title: Object.freeze({ ...variant.title }),
          target: Object.freeze({ ...variant.target }),
        }),
      ),
    });
  }
  return Object.freeze({
    ...story,
    ...description,
    variants: ownVariants(story.variants, (variant) =>
      Object.freeze({
        ...variant,
        title: Object.freeze({ ...variant.title }),
      }),
    ),
  });
}

export interface StoryMatch {
  readonly story: LabStory;
  readonly variantId?: string;
}

export class StoryCatalog {
  readonly stories: readonly LabStory[];

  constructor(stories: readonly LabStory[]) {
    const ids = new Set<string>();
    for (const story of stories) {
      if (!IDENTIFIER.test(story.id) || ids.has(story.id)) {
        throw new Error(`Invalid or duplicate story: ${story.id}`);
      }
      ids.add(story.id);
      if (!story.variants.length) throw new Error(`Story has no variants: ${story.id}`);
      const variants = new Set<string>();
      for (const variant of story.variants) {
        if (!IDENTIFIER.test(variant.id) || variants.has(variant.id)) {
          throw new Error(`Invalid or duplicate variant: ${story.id}/${variant.id}`);
        }
        variants.add(variant.id);
      }
      if (![story.width, story.height].every((value) => Number.isSafeInteger(value) && value > 0)) {
        throw new Error(`Invalid preview dimensions: ${story.id}`);
      }
      if (!/^[\w.-]+(?:\/[\w.-]+)+$/.test(story.source) || story.source.includes("..")) {
        throw new Error(`Invalid source path: ${story.id}`);
      }
    }
    this.stories = Object.freeze(stories.map(ownStory));
    for (const panel of ["foundation", "business"] as const) {
      if (!stories.some((story) => story.panel === panel)) {
        throw new Error(`Empty component panel: ${panel}`);
      }
    }
  }

  story(id: string): LabStory {
    const story = this.stories.find((candidate) => candidate.id === id);
    if (!story) throw new Error(`Unknown story: ${id}`);
    return story;
  }

  first(panel: LabPanel, level: LabLevel): LabStory {
    const first = this.stories.find((story) => story.panel === panel && matchesLevel(story, level));
    if (!first) throw new Error(`Empty catalog: ${panel}/${level}`);
    return first;
  }

  search(
    panel: LabPanel,
    level: LabLevel,
    query: string,
    locale: LabLocale,
  ): readonly StoryMatch[] {
    const term = query.trim().toLocaleLowerCase(locale);
    const words = term.split(/\s+/);
    const results: StoryMatch[] = [];
    for (const story of this.stories) {
      if (story.panel !== panel || !matchesLevel(story, level)) continue;
      if (!term) {
        results.push({ story });
        continue;
      }
      const name = story.title.en.toLocaleLowerCase(locale);
      if (term === story.id || term === name) {
        results.unshift({ story });
        continue;
      }
      const searchable = [
        story.id,
        story.source,
        name,
        localize(story.title, locale),
        localize(story.group, locale),
        localize(story.summary, locale),
      ]
        .join(" ")
        .toLocaleLowerCase(locale);
      const remaining = words.filter((word) => !searchable.includes(word));
      if (!remaining.length) {
        results.push({ story });
        continue;
      }
      const variant = story.variants.find(({ id, title }) => {
        const text = `${id} ${localize(title, locale)}`.toLocaleLowerCase(locale);
        return remaining.every((word) => text.includes(word));
      });
      if (variant) results.push({ story, variantId: variant.id });
    }
    return results;
  }
}

export const catalog = new StoryCatalog([...foundationStories, ...businessStories]);
