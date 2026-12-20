import type { FlameClient } from "@flame/runtime-client";
import type { RuntimeServerScope } from "@/features/connection/public/services";
import type { MessageSave } from "@/features/chat/public/messageSave";
import type { ClientHost } from "@/platform/host";
import { createImageExport } from "@/platform/imageExport";
import { IMAGE_FILENAME_STEM } from "@/app/product";

export function createMessageSave(
  client: () => FlameClient,
  scope: RuntimeServerScope,
  saveFile: ClientHost["saveFile"],
): MessageSave {
  return {
    image: createImageExport(IMAGE_FILENAME_STEM, saveFile),
    async attachment(content) {
      const reading = new AbortController();
      const stop = scope.subscribeReplacement(() => reading.abort());
      try {
        const bytes = await client().content.read(content, reading.signal);
        reading.signal.throwIfAborted();
        return saveFile({ filename: content.name ?? "attachment", mime: content.mediaType, bytes });
      } finally {
        stop();
      }
    },
  };
}
