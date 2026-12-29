import type {
  CapturedFile,
  CapturedInteraction,
  CapturedMessage,
  CapturedToolResult,
  PluginComponentProps,
  WorkbenchContext,
} from "@flame/component-sdk";
import type { ComponentType, ReactNode } from "react";

/**
 * Only the host sees the pre-admission inputs. NativeComponentMount projects
 * one captured target and its authorized operations into the actual export.
 */
export type HostContext = WorkbenchContext & {
  readonly file?: Readonly<CapturedFile>;
  readonly toolResult?: Readonly<CapturedToolResult>;
  readonly message?: CapturedMessage;
  readonly interaction?: CapturedInteraction;
};

export type HostComponent = ComponentType<
  PluginComponentProps<unknown, unknown, HostContext> & {
    /** What shows until the component has drawn. */
    waiting?: ReactNode;
    /** What shows once its Runtime has closed the component. */
    fallback?: ReactNode;
  }
>;
