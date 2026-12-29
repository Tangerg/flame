import { z } from "zod";

export function portableSchema(
  value: z.ZodType,
  io: "input" | "output" = "output",
) {
  return z.toJSONSchema(value, {
    target: "draft-2020-12",
    io,
    override: ({ zodSchema, jsonSchema }) => {
      // Frame's date-time predicate owns calendar and offset validation.
      // Zod also emits an expression outside the portable pattern language.
      if (
        zodSchema instanceof z.iso.ZodISODateTime &&
        jsonSchema.format === "date-time"
      ) {
        delete jsonSchema.pattern;
      }
    },
  });
}
