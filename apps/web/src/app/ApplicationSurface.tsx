import type { ReactNode } from "react";
import {
  ClipboardReceiptProvider,
  type CopyReceipt,
  FileIconContext,
  FontScaleProvider,
} from "@flame/ui";
import { HostProviderGlyph } from "@flame/component-sdk/host";
import { fileIconGlyph } from "@/ui/icons/index";
import { providerGlyph } from "@/ui/icons/providerIcon";
import { QueryClientProvider } from "@tanstack/react-query";
import { MotionConfig } from "motion/react";
import { CodeHighlighting } from "@/lib/highlight/CodeHighlighting";
import { useMotionScale, useUiFontSize } from "@/lib/appearance";
import { queryClient } from "@/lib/queryClient";
import { ApplicationWordings } from "./wordings";

/**
 * Both the application root and separately owned native component roots use
 * these pure presentation providers. Starting the private UI kernel stays in App.
 */
export function ApplicationSurface({
  children,
  onCopyReceipt,
}: {
  children: ReactNode;
  onCopyReceipt?(receipt: CopyReceipt): void;
}) {
  const fontSize = useUiFontSize();
  const motionScale = useMotionScale();
  const content = onCopyReceipt ? (
    <ClipboardReceiptProvider onReceipt={onCopyReceipt}>{children}</ClipboardReceiptProvider>
  ) : (
    children
  );
  return (
    <QueryClientProvider client={queryClient}>
      <MotionConfig reducedMotion={motionScale === 0 ? "always" : "user"}>
        <FontScaleProvider fontSize={fontSize}>
          <CodeHighlighting>
            <FileIconContext value={fileIconGlyph}>
              <HostProviderGlyph value={providerGlyph}>
                <ApplicationWordings>{content}</ApplicationWordings>
              </HostProviderGlyph>
            </FileIconContext>
          </CodeHighlighting>
        </FontScaleProvider>
      </MotionConfig>
    </QueryClientProvider>
  );
}
