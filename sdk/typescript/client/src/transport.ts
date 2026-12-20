import type { CommandIn, Content, ContentDecision } from "@flame/runtime-client/wire";
import type { JSONRPC_VERSION, RpcId, RpcMessage } from "./rpcMessage";
import type { WireMethodName } from "@flame/runtime-client/methods";

export const RUNTIME_WATCH_METHOD = "runtime.watch" satisfies WireMethodName;

export interface TransportRequest {
  jsonrpc: typeof JSONRPC_VERSION;
  id: RpcId;
  method: WireMethodName;
  params?: unknown;
}

export interface TransportResponseMetadata {
  requestId?: string;
}

export interface TransportMessageMetadata extends TransportResponseMetadata {
  readonly eventStream?: {
    readonly cursor: string | undefined;
    readonly idSet: boolean;
  };
}

export type TransportEvent =
  | {
      type: "message";
      message: RpcMessage;
      requestRpcId: RpcId;
      metadata?: TransportMessageMetadata;
      consumed?: (delivery: Promise<void>) => void;
    }
  | {
      type: "streamEnd";
      requestRpcId: RpcId;
      error?: Error;
      metadata?: TransportResponseMetadata;
    };

export interface ContentUpload {
  key: string;
  purpose: "attachment" | "restore" | "package";
  name?: string;
  mediaType: string;
  data: Uint8Array;
}

export interface Transport {
  readonly content: {
    stage(upload: ContentUpload, signal?: AbortSignal): Promise<ContentDecision>;
    read(content: Content, signal?: AbortSignal): Promise<Uint8Array<ArrayBuffer>>;
  };
  readonly needsDiscovery?: boolean;
  send(msg: TransportRequest, signal?: AbortSignal, options?: TransportSendOptions): Promise<void>;
  recv(): AsyncIterable<TransportEvent>;
  close(): Promise<void>;
}

export interface TransportSendOptions {
  // Observers settle each notification before the next frame or EOF.
  awaitConsumption?: boolean;
  command?: CommandIn;
  realmCredential?: string;
  scope?: string;
}
