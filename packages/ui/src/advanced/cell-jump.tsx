import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { Button } from "../basic/button";
import { Form, FormField } from "./form";
import { Popover } from "../basic/popover";
import { Input } from "../basic/text-field";
import { layout, radius } from "../tokens.stylex";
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
  popup: {
    width: "min(21rem, var(--available-width))",
    maxHeight: "var(--available-height)",
    overflowY: "auto",
    padding: layout.compactGutter,
    borderRadius: radius.floatingPanel,
  },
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
      <Popover.Content
        aria-label={labels.field}
        placement="bottom start"
        offset={6}
        initialFocus={input}
        finalFocus={() => !jumped.current}
        {...stylex.props(styles.popup)}
      >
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
      </Popover.Content>
    </Popover>
  );
}
