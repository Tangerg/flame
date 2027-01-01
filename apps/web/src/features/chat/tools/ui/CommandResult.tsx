import { useLayoutEffect, useState } from "react";
import {
  CommandOutput,
  recordedResultText,
  type TerminalLine,
  terminalLines,
  TerminalText,
} from "@flame/component-sdk/recorded-result";
import type { ToolCall } from "@/features/agent/public/sessionView";
import { useLocale } from "@/lib/i18n/index";
import type { LiveText } from "@/lib/liveText";
import { useContentVisible } from "@/ui/index";

function useLinesSoFar(output: LiveText | undefined): readonly TerminalLine[] | undefined {
  const visible = useContentVisible();
  const [lines, setLines] = useState<readonly TerminalLine[]>();
  useLayoutEffect(() => {
    if (!output || !visible) return;
    const terminal = new TerminalText();
    let read = 0;
    const take = () => {
      const text = output.read();
      terminal.append(text.slice(read));
      read = text.length;
      const lines = terminal.lines();
      setLines(lines.length > 0 ? lines : undefined);
    };
    take();
    return output.subscribe(take);
  }, [output, visible]);
  return lines;
}

/** A command and what it writes, in one place from its start until long after its end. */
export function CommandResult({ tool }: { tool: ToolCall }) {
  const locale = useLocale();
  const soFar = useLinesSoFar(tool.output);
  const written =
    tool.result === undefined ? soFar : terminalLines(recordedResultText(tool.result));
  return (
    <CommandOutput
      command={tool.command}
      written={written}
      page={tool.outputPage}
      locale={locale}
    />
  );
}
