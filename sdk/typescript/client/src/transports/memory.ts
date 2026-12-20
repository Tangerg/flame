import { createPushPullChannel } from "../channel";
import type {
  Transport,
  TransportEvent,
  TransportMessageMetadata,
  TransportRequest,
} from "../transport";
import type { WireMethodName } from "@flame/runtime-client/methods";
import { isResponse, type RpcId, type RpcMessage } from "../rpcMessage";

export interface MemoryTransport extends Transport {
  inject(msg: RpcMessage, metadata?: TransportMessageMetadata, requestRpcId?: RpcId): void;
  endStream(requestRpcId: RpcId): void;
  outbox(): TransportRequest[];
  waitForRequest<M extends WireMethodName>(
    method: M,
    matches?: (message: TransportRequest) => boolean,
  ): Promise<TransportRequest & { method: M }>;
}

export function createMemoryTransport(): MemoryTransport {
  const sent: TransportRequest[] = [];
  const channel = createPushPullChannel<TransportEvent>({
    capacity: "unbounded",
  });
  let outbound = Promise.withResolvers<void>();
  const deliver = (event: TransportEvent) => {
    if (!channel.tryPush(event)) throw new Error("transport closed");
  };

  return {
    content: {
      async stage() {
        throw new Error("Memory transport cannot stage Runtime content");
      },
      async read() {
        throw new Error("Memory transport cannot read Runtime content");
      },
    },
    async send(msg) {
      if (channel.closed) throw new Error("transport closed");
      sent.push(msg);
      outbound.resolve();
      outbound = Promise.withResolvers<void>();
    },
    recv: () => channel.iterator(),
    async close() {
      channel.close();
      outbound.resolve();
    },
    inject(msg, metadata, requestRpcId) {
      const owner = requestRpcId ?? (isResponse(msg) ? msg.id : undefined);
      if (owner === undefined) {
        throw new Error("notification injection requires its owning request RPC id");
      }
      deliver({
        type: "message",
        message: msg,
        requestRpcId: owner,
        metadata,
      });
    },
    endStream(requestRpcId) {
      deliver({ type: "streamEnd", requestRpcId });
    },
    outbox() {
      return [...sent];
    },
    async waitForRequest<M extends WireMethodName>(
      method: M,
      matches?: (message: TransportRequest) => boolean,
    ) {
      while (true) {
        const request = sent.find(
          (message): message is TransportRequest & { method: M } =>
            message.method === method && (matches?.(message) ?? true),
        );
        if (request) return request;
        if (channel.closed) throw new Error(`transport closed before sending ${method}`);
        await outbound.promise;
      }
    },
  };
}
