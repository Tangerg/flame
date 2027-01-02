import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { Button } from "../basic/button";
import { Form, FormField } from "./form";
import { Popover } from "../basic/popover";
import { Input } from "../basic/text-field";
import { Tooltip } from "../basic/tooltip";

const styles = stylex.create({
  // What stands after it keeps its place whatever the address.
  trigger: { width: "6.5rem", flexShrink: 0, justifyContent: "flex-start" },
  address: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    fontVariantNumeric: "tabular-nums",
  },
  panel: { width: "21rem" },
});

export function CellJump({
  address,
  labels,
  onJump,
}: {
  address: string;
  labels: { open: string; field: string; go: string };
  /** Focus the destination, or return the reason the address was refused. */
  onJump(address: string): string | undefined;
}) {
  const [entry, setEntry] = useState<string>();
  const [error, setError] = useState<string>();
  const input = useRef<HTMLInputElement>(null);
  const jumped = useRef(false);
  return (
    <Popover
      open={entry !== undefined}
      onOpenChange={(open) => {
        if (open) {
          jumped.current = false;
          setError(undefined);
        }
        setEntry(open ? address : undefined);
      }}
    >
      <Popover.Trigger>
        <Tooltip.Button
          aria-label={labels.open}
          variant="ghost"
          size="sm"
          {...stylex.props(styles.trigger)}
        >
          <bdi dir="ltr" {...stylex.props(styles.address)}>
            {address}
          </bdi>
        </Tooltip.Button>
      </Popover.Trigger>
      <Popover.Content
        aria-label={labels.field}
        placement="bottom start"
        initialFocus={input}
        finalFocus={() => !jumped.current}
      >
        <Popover.Dialog {...stylex.props(styles.panel)}>
          <Form
            onSubmit={(event) => {
              event.preventDefault();
              if (entry === undefined) return;
              const issue = onJump(entry.trim());
              if (issue) {
                setError(issue);
                return;
              }
              jumped.current = true;
              setEntry(undefined);
            }}
          >
            <FormField
              label={labels.field}
              error={error}
              action={<Button type="submit">{labels.go}</Button>}
            >
              <Input
                ref={input}
                dir="ltr"
                autoComplete="off"
                spellCheck={false}
                value={entry ?? address}
                onFocus={(event) => event.currentTarget.select()}
                onChange={(event) => {
                  setEntry(event.target.value);
                  setError(undefined);
                }}
              />
            </FormField>
          </Form>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}
