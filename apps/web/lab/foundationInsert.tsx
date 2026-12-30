import { At, Image, TextQuote, FileText } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { Dropdown, Input, InsertMenu } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function InsertMenuExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const field = useRef<HTMLInputElement>(null);
  const [value, setValue] = useState(variant === views.plain.id ? "" : copy.bankFerry);

  function capture(text?: string) {
    const input = field.current;
    if (!input) return null;
    const start = input.selectionStart;
    const end = input.selectionEnd;
    return () => {
      if (field.current !== input) return false;
      input.focus();
      if (text === undefined) {
        input.setSelectionRange(start, end);
      } else {
        input.setRangeText(text, start ?? 0, end ?? 0, "end");
        setValue(input.value);
        observe("insert", text);
      }
      return true;
    };
  }

  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <Input
        ref={field}
        value={value}
        onChange={(event) => setValue(event.target.value)}
        placeholder={copy.messagePrompt}
        aria-label={copy.composeText}
      />
      <div>
        <InsertMenu
          label={copy.insertTitle}
          origin={{ field, capture: () => capture() }}
          files={{
            label: copy.insertPhoto,
            icon: Image,
            accept: "image/*",
            multiple: true,
            unavailable: variant === views.disabled.id ? copy.textOnly : undefined,
            onFiles: (files) => capture(files.map((file) => file.name).join(", "))?.(),
          }}
        >
          <InsertMenu.Item
            label={copy.insertPerson}
            icon={At}
            shortcut="@"
            capture={() => capture("@")}
          />
          <InsertMenu.Item
            label={copy.insertQuote}
            icon={TextQuote}
            shortcut=">"
            unavailable={value.trim() ? copy.quoteFirst : undefined}
            capture={() => capture("> ")}
          />
          {!value && (
            <Dropdown.Section>
              <Dropdown.Header>{copy.recentFiles}</Dropdown.Header>
              <InsertMenu.Item
                label={copy.notesFile}
                icon={FileText}
                capture={() => capture(copy.notesFile)}
              />
            </Dropdown.Section>
          )}
        </InsertMenu>
      </div>
    </div>
  );
}
