import type {
  CapturedFile,
  CapturedInteraction,
  CapturedMessage,
  CapturedToolResult,
  PluginComponent,
  WorkbenchContext,
} from "@flame/component-sdk";

// Only the host sees the pre-admission inputs. NativeComponentMount projects
// one captured target and its authorized operations into the actual export.
export type HostContext = WorkbenchContext & {
  readonly file?: Readonly<CapturedFile>;
  readonly toolResult?: Readonly<CapturedToolResult>;
  readonly message?: CapturedMessage;
  readonly interaction?: CapturedInteraction;
};

export type HostComponent = PluginComponent<unknown, unknown, HostContext>;
