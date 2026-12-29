import type { ReactNode } from "react";
import type { ComposerReference, Translate } from "@flame/component-sdk";
import {
  formatMoment,
  CommentList,
  Markdown,
  Metadata,
  PanelSection,
} from "@flame/ui";
import { ExternalLink } from "./checks";
import type { Comment, Work } from "./operations";
import { QuoteButton } from "./quotableRow";
import { commentQuote } from "./quotes";

/** Each comment as it reads now. The review also keeps how it read before. */
function current(discussion: readonly Comment[]): Comment[] {
  const comments = new Map<string, Comment>();
  for (const comment of discussion) {
    const known = comments.get(String(comment.id));
    if (
      !known ||
      Date.parse(known.updatedAt) <= Date.parse(comment.updatedAt)
    ) {
      comments.set(String(comment.id), comment);
    }
  }
  return [...comments.values()];
}

export function Discussion({
  work,
  description,
  actions,
  feedback,
  onQuote,
  locale,
  t,
}: {
  work: Work;
  description: ReactNode;
  actions: ReactNode;
  feedback: ReactNode;
  onQuote?(reference: ComposerReference): void;
  locale: string;
  t: Translate;
}) {
  const comments = current(work.discussion);
  return (
    <PanelSection
      title={t("discussion")}
      description={description}
      actions={actions}
    >
      {feedback}
      {comments.length > 0 ? (
        <CommentList
          messages={comments.map((comment) => ({
            id: String(comment.id),
            author: comment.author,
            time: (
              <>
                <ExternalLink href={comment.url} quiet>
                  <time dateTime={comment.createdAt}>
                    {formatMoment(locale, comment.createdAt)}
                  </time>
                </ExternalLink>
                {comment.updatedAt !== comment.createdAt && (
                  <span>{t("comment.edited")}</span>
                )}
              </>
            ),
            text: comment.body,
            actions: onQuote && (
              <QuoteButton
                t={t}
                onQuote={() => onQuote(commentQuote(work, comment))}
              />
            ),
          }))}
          renderText={(text) => (
            <Markdown size="sm" breaks html>
              {text}
            </Markdown>
          )}
        />
      ) : (
        <Metadata>{t("discussion.empty")}</Metadata>
      )}
    </PanelSection>
  );
}
