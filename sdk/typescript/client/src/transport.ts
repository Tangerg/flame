import type {
  CommandIn,
  Content,
  ContentDecision,
  DiscoverResponse,
} from "@flame/runtime-client/wire";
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
  readonly streamed?: boolean;
  /** Pins a discovery only after the pending call accepts its entire result. */
  readonly confirmDiscovery?: (
    info: Pick<DiscoverResponse, "scope" | "revision" | "build">,
  ) => void;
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

export interface PreparedUpload extends ContentUpload {
  key: string;
  scope: string;
  sha256: string;
}

export interface ContentUpload {
  purpose: "attachment" | "restore" | "package";
  name?: string;
  mediaType: string;
  data: Uint8Array;
}

export interface Transport {
  readonly content: {
    // Persist dispatch after preflight, immediately before sending any bytes.
    stage(
      upload: PreparedUpload,
      signal?: AbortSignal,
      beforeDispatch?: () => void,
    ): Promise<ContentDecision>;
    read(content: Content, signal?: AbortSignal, scope?: string): Promise<Uint8Array<ArrayBuffer>>;
  };
  readonly needsDiscovery?: boolean;
  send(msg: TransportRequest, signal?: AbortSignal, options?: TransportSendOptions): Promise<void>;
  recv(): AsyncIterable<TransportEvent>;
  close(): Promise<void>;
}

export interface TransportSendOptions {
  /** Observers settle each notification before the next frame or EOF. */
  awaitConsumption?: boolean;
  command?: CommandIn;
  realmCredential?: string;
  scope?: string;
}
