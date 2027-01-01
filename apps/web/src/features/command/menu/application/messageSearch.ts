import type { FoundMessages } from "@flame/component-sdk";
import { useDebouncedValue } from "@tanstack/react-pacer";
import { DATA_PROVIDER } from "@/extensions/dataProvider";
import { createParameterizedDataQuery } from "@/extensions/dataQuery";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { FOUND_MESSAGES_KEY } from "@/features/command/public/messageSearch";

const useFoundMessages = createParameterizedDataQuery<string, FoundMessages>(FOUND_MESSAGES_KEY, {
  staleTime: 0,
  keepsLast: () => true,
});

/**
 * Finds messages by their words, when a plugin can. The last answer stays until the next one
 * is here.
 */
export function useMessageSearch(query: string | undefined) {
  const searchable = useExtensionPoint(DATA_PROVIDER).some(({ key }) => key === FOUND_MESSAGES_KEY);
  const asked = searchable ? query : undefined;
  const [settled] = useDebouncedValue(asked, { wait: 120, leading: true });
  const { data, error, isPlaceholderData } = useFoundMessages(
    asked === undefined ? undefined : settled,
  );
  const answered = settled === asked && !isPlaceholderData;
  return {
    messages: asked === undefined ? undefined : data?.messages,
    incomplete: answered && data?.incomplete === true,
    error: answered ? error : null,
    isPending: asked !== undefined && !(answered && (data || error)),
  };
}
