import type { ComponentProps, ReactNode } from "react";
import { Notice, type NoticeAction } from "./notice";
import { SkeletonList } from "./skeleton";

export interface AsyncContentProps<T> {
  value: T | undefined;
  loading: ComponentProps<typeof SkeletonList>;
  failure?: {
    title?: string;
    staleTitle: string;
    message: string;
    retry: NoticeAction;
  };
  children?(value: T): ReactNode;
}

export function AsyncContent<T>({
  value,
  loading,
  failure,
  children,
}: AsyncContentProps<T>) {
  return (
    <>
      {failure && (
        <Notice
          status="danger"
          title={value === undefined ? failure.title : failure.staleTitle}
          action={failure.retry}
        >
          {failure.message}
        </Notice>
      )}
      {value !== undefined
        ? children?.(value)
        : !failure && <SkeletonList {...loading} />}
    </>
  );
}
