import { useEffect } from "react";
import {
  useContextState,
  useKeptState,
  type WorkbenchContext,
} from "@flame/component-sdk";
import { isErrorType } from "@flame/runtime-client";
import { z } from "zod";
import { METHODS } from "./methods";
import type { Operations } from "./operations";
import { pullKey, type Reference } from "./references";
import { refusalCode } from "./refusals";
import { useCommand } from "./useCommand";

const comment = z.strictObject({
  commit: z.string().min(1),
  text: z.string().min(1),
  pending: z.string().min(1).optional(),
  unconfirmed: z.literal(true).optional(),
});

export function usePublication(
  context: WorkbenchContext,
  operations: Operations,
  reference: Reference,
  {
    scope,
    current,
    published,
    moved,
  }: {
    scope: string;
    current?: string;
    published(): void;
    /** Only the newest commits take a review, and these no longer are. */
    moved(): void;
  },
) {
  const [draft, keep, issue] = useKeptState(
    context,
    `comment/${scope}`,
    (value) => comment.safeParse(value).data,
  );
  const [address, setAddress] = useContextState<string>(context);
  const command = useCommand(
    context,
    operations,
    METHODS.publish,
    `github-review-publication/${pullKey(reference)}`,
    {
      settled({ url }) {
        setAddress(url);
        published();
      },
      refused(error) {
        if (refusalCode(error) === "conflict") moved();
        if (isErrorType(error, "outcome_unknown")) {
          keep((value) => value && { ...value, unconfirmed: true });
        }
      },
    },
  );
  const pending = draft?.pending;
  useEffect(() => {
    if (!pending || pending !== command.idempotencyKey) return;
    return operations.observeRecovery(METHODS.publish, pending, (result) => {
      keep((value) => {
        if (value?.pending !== pending) return value;
        if (result.type === "confirmed") return undefined;
        return { ...value, pending: undefined };
      });
    });
  }, [operations, command.idempotencyKey, pending, keep]);
  const unconfirmed =
    draft?.unconfirmed || (!!pending && pending !== command.idempotencyKey);
  return {
    draft,
    issue,
    current,
    unconfirmed,
    edit(text: string, commit: string) {
      if (!text && isErrorType(command.error, "outcome_unknown")) {
        command.leave();
      }
      keep(
        text
          ? { text, commit, unconfirmed: unconfirmed || undefined }
          : undefined,
      );
    },
    command,
    /** Where the last comment went. */
    address,
    publish() {
      if (
        !current ||
        draft?.commit !== current ||
        !draft.text.trim() ||
        command.busy
      ) {
        return;
      }
      const { repository, number } = reference;
      setAddress(undefined);
      void command.send(
        {
          repository,
          number,
          commitId: current,
          event: "COMMENT",
          body: draft.text.trim(),
        },
        () => keep((value) => (value === draft ? undefined : value)),
        (pending) =>
          keep((value) => (value === draft ? { ...draft, pending } : value)),
      );
    },
  };
}

export type Publication = ReturnType<typeof usePublication>;
