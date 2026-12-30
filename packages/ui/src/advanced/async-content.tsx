import type { ReactNode } from "react";
import { Notice, type NoticeAction } from "../basic/notice";

export interface AsyncContentProps<T> {
  value: T | undefined;
  loading: ReactNode;
  failure?: {
    status?: "warning" | "danger";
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
          status={failure.status ?? "danger"}
          title={value === undefined ? failure.title : failure.staleTitle}
          action={failure.retry}
        >
          {failure.message}
        </Notice>
      )}
      {value !== undefined ? children?.(value) : !failure && loading}
    </>
  );
}
