import type { Translate } from "@flame/component-sdk";
import { RecordSummary, RevisionChoice, type RevisionSide } from "@flame/ui";
import { layout } from "@flame/ui/tokens.stylex";
import { type Draft, edit } from "./ratings";
import { ratings } from "./ratings.generated";

const fields = ["rating", "text"] as const;
type Field = (typeof fields)[number];

export type Review = {
  mine: Draft;
  current: Draft;
  choices: Partial<Record<Field, RevisionSide>>;
};

export function reviewFeedback(
  review: Review,
  onChange: (next: Review) => void,
  t: Translate,
) {
  const { mine, current, choices } = review;
  const base = edit(mine.previous);
  const conflicts = fields.filter(
    (field) =>
      mine[field] !== base[field] &&
      current[field] !== base[field] &&
      current[field] !== mine[field],
  );
  function selected(field: Field) {
    if (conflicts.includes(field)) {
      return choices[field] === "mine" ? mine : current;
    }
    return mine[field] === base[field] ? current : mine;
  }
  function display(field: Field, value: Draft) {
    if (field === "text") return value.text || t("noNote");
    if (!value.rating) return t("noRating");
    return value.rating === ratings.positive ? t("good") : t("poor");
  }
  const merged: Draft = {
    previous: current.previous,
    rating: selected("rating").rating,
    text: selected("text").text,
  };
  return {
    title: t(conflicts.length ? "choose" : "merged"),
    merged: conflicts.some((field) => !choices[field]) ? undefined : merged,
    fields: (
      <div style={{ display: "grid", gap: layout.fieldGap }}>
        {fields.map((field) => {
          const label = t(field === "rating" ? "rating" : "note");
          return conflicts.includes(field) ? (
            <RevisionChoice
              key={field}
              autoFocus={field === conflicts[0]}
              label={label}
              mine={{ label: t("common.keepMine"), text: display(field, mine) }}
              theirs={{
                label: t("common.keepCurrent"),
                text: display(field, current),
              }}
              value={choices[field]}
              onValueChange={(side) =>
                onChange({ ...review, choices: { ...choices, [field]: side } })
              }
            />
          ) : (
            <RecordSummary
              key={field}
              title={label}
              description={
                <span style={{ whiteSpace: "pre-wrap" }}>
                  {display(field, merged)}
                </span>
              }
            />
          );
        })}
      </div>
    ),
  };
}
