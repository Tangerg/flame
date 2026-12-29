import { canonicalJSON, parseJSON } from "@flame/backend-sdk";
import type {
  Revision,
  SettledSuggestion,
  SuggestionValue,
} from "../contracts/capability";
import type { AdoptedEdit } from "../contracts/content";
import { refusal } from "./refusal";

export function operationsOf(operationsJSON: string): unknown[] {
  return (parseJSON(operationsJSON) as { operations: unknown[] }).operations;
}

/**
 * Edits proposed for one revision. A person settles them once. Saving the draft
 * that took them over then names the revision that holds them.
 */
export class Suggestion {
  readonly #value: SuggestionValue;

  constructor(value: SuggestionValue) {
    this.#value = value;
  }

  settle(
    status: SettledSuggestion["status"],
    chosen: number[],
    settledAt: string,
  ): SettledSuggestion {
    const value = this.#value;
    if (value.status !== "pending") {
      throw refusal(
        "suggestion_state",
        `the suggestion is already ${value.status}`,
      );
    }
    const offered = operationsOf(value.operationsJSON).length;
    if (
      (status === "adopted") !== chosen.length > 0 ||
      chosen.some(
        (index, position) =>
          index >= offered || (position > 0 && index <= chosen[position - 1]!),
      )
    ) {
      throw refusal(
        "invalid_suggestion",
        "choose distinct operations in their original order for adoption only",
      );
    }
    return { ...value, status, chosen, settledAt };
  }

  /**
   * A link describes an unchanged operation, never a best-effort match after a
   * rebase.
   */
  publish(
    revision: Revision,
    edits: readonly unknown[],
    links: readonly AdoptedEdit[],
  ): SettledSuggestion {
    const value = this.#value;
    if (
      value.status !== "adopted" ||
      value.revision !== revision.parent ||
      value.publication
    ) {
      throw refusal(
        "invalid_suggestion",
        "the suggestion does not belong to this draft",
      );
    }
    const offered = operationsOf(value.operationsJSON);
    const choices = links.map(({ choice }) => choice).sort((a, b) => a - b);
    if (
      new Set(choices).size !== choices.length ||
      links.some(
        ({ position, choice }) =>
          !value.chosen.includes(choice) ||
          position >= edits.length ||
          canonicalJSON(edits[position]) !== canonicalJSON(offered[choice]),
      )
    ) {
      throw refusal(
        "invalid_suggestion",
        "the saved edit differs from the adopted operation",
      );
    }
    return { ...value, publication: { revision: revision.id, choices } };
  }
}
