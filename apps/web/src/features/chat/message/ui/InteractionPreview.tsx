import * as stylex from "@stylexjs/stylex";
import { isJSONObject, stringifyJSON, type JSONValue } from "@frame/sdk/json";
import { Facts, Metadata } from "@flame/ui";
import { type } from "@flame/ui/tokens.stylex";
import { useLocale, useT } from "@/lib/i18n/index";

const VISIBLE_FIELDS = 4;
const styles = stylex.create({
  text: {
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    overflow: "hidden",
  },
});

function valueText(value: unknown, list: Intl.ListFormat): string {
  if (typeof value === "string" && value.trim()) return value;
  if (
    Array.isArray(value) &&
    value.length &&
    value.every((item): item is string => typeof item === "string" && item.trim().length > 0)
  ) {
    return list.format(value);
  }
  return stringifyJSON(value);
}

export function InteractionPreview({ action, payload }: { action: string; payload: JSONValue }) {
  const t = useT();
  const list = new Intl.ListFormat(useLocale(), { style: "narrow" });
  const fields = isJSONObject(payload) ? Object.entries(payload) : undefined;
  return (
    <>
      <div dir="auto" {...stylex.props(styles.text)}>
        {action}
      </div>
      {fields && fields.length > 0 && (
        <>
          <Facts
            layout="pairs"
            values={fields
              .slice(0, VISIBLE_FIELDS)
              .map(([name, value]) => [
                name,
                <span {...stylex.props(styles.text)}>{valueText(value, list)}</span>,
              ])}
          />
          {fields.length > VISIBLE_FIELDS && (
            <Metadata>
              {t("message.user.fields", { shown: VISIBLE_FIELDS, total: fields.length })}
            </Metadata>
          )}
        </>
      )}
      {!fields && (
        <div dir="auto" {...stylex.props(styles.text, type.uiSm)}>
          {valueText(payload, list)}
        </div>
      )}
    </>
  );
}
