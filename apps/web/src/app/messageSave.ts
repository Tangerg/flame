import type { FlameClient } from "@flame/runtime-client";
import { attachmentBytes } from "@/features/agent/public/contentBlock";
import type { RuntimeServerScope } from "@/features/connection/public/services";
import type { MessageSave } from "@/features/chat/public/messageSave";
import type { ClientHost } from "@/platform/host";
import { createImageExport } from "@/platform/imageExport";
import { IMAGE_FILENAME_STEM } from "./product";

export function createMessageSave(
  client: () => FlameClient,
  scope: RuntimeServerScope,
  saveFile: ClientHost["saveFile"],
): MessageSave {
  return {
    image: createImageExport(IMAGE_FILENAME_STEM, saveFile),
    async attachment(file) {
      const { content } = file;
      const reading = new AbortController();
      let stop: (() => void) | undefined;
      try {
        const bytes = await attachmentBytes(file, (source) => {
          stop = scope.subscribeReplacement(() => reading.abort());
          return client().content.read(source, reading.signal);
        });
        reading.signal.throwIfAborted();
        return saveFile({ filename: content.name ?? "attachment", mime: content.mediaType, bytes });
      } finally {
        stop?.();
      }
    },
  };
}
