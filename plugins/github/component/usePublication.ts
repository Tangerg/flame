import { useState } from "react";
import { useContextState, type WorkbenchContext } from "@flame/component-sdk";
import { METHODS } from "./methods";
import type { Operations, Version } from "./operations";
import { pullKey, type Reference } from "./references";
import { refusalCode } from "./refusals";
import { useCommand } from "./useCommand";

/** A comment for everyone on GitHub. What was written stays until it is out. */
export function usePublication(
  context: WorkbenchContext,
  operations: Operations,
  reference: Reference,
  {
    published,
    moved,
  }: {
    published(): void;
    /** Only the newest commits take a review, and these no longer are. */
    moved(): void;
  },
) {
  const [draft, setDraft] = useState("");
  const [address, setAddress] = useContextState<string>(context);
  const command = useCommand(
    context,
    operations,
    METHODS.publish,
    `github-review-publication/${pullKey(reference)}`,
    {
      settled({ body, url }) {
        setAddress(url);
        setDraft((draft) => (draft.trim() === body.trim() ? "" : draft));
        published();
      },
      refused(error) {
        if (refusalCode(error) === "conflict") moved();
      },
    },
  );
  return {
    draft,
    setDraft,
    command,
    /** Where the last comment went. */
    address,
    publish({ headSha }: Version) {
      const { repository, number } = reference;
      setAddress(undefined);
      void command.send({
        repository,
        number,
        commitId: headSha,
        event: "COMMENT",
        body: draft.trim(),
      });
    },
  };
}

export type Publication = ReturnType<typeof usePublication>;
