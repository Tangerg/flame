import { useEffect } from "react";
import { projectNumber } from "@frame/sdk/json";
import {
  bindOperations,
  type PluginComponentProps,
} from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

export function SessionSearch({ context }: PluginComponentProps) {
  useEffect(() => {
    if (!context.binding) {
      throw new Error("missing the session search contribution");
    }
    const { query } = bindOperations<MethodInputs, MethodOutputs>(
      context,
      CAPABILITY_JSON,
      { scope: "installation", reference: context.binding.installationId },
    );
    return context.registerMessageSearch(async (words, signal) => {
      const { matches, incomplete } = await query(
        "flame.session-search/find.v1",
        { query: words },
        signal,
      );
      return {
        incomplete,
        messages: matches.map((match) => ({
          ...match,
          found: match.found.map(({ start, end }) => ({
            start: projectNumber(start),
            end: projectNumber(end),
          })),
        })),
      };
    });
  }, [context]);
  return null;
}
