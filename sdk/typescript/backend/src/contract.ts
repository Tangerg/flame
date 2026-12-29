import {
  Capability as PortableCapability,
  captureDescriptor,
  digestJSON,
  exactFields,
  type MethodDescriptor,
} from "@frame/sdk/node";
import { validName } from "@frame/sdk";
import wire from "./protocol.generated.json";

export type { MethodDescriptor } from "@frame/sdk/node";
export type Method = ReturnType<PortableCapability["method"]>;
export const PROTOCOL = wire.constants.contractProtocol;

export interface CapabilityDescriptor {
  readonly protocol: string;
  readonly reference: string;
  readonly composition: "collection" | "selection" | "decoration";
  readonly scope: string;
  readonly snapshotStreams?: readonly string[];
  readonly methods: readonly MethodDescriptor[];
}

/**
 * A Flame contract adds composition and scope to the portable service a
 * backend exports or imports.
 */
export class Capability {
  readonly descriptor: CapabilityDescriptor;
  readonly identity: string;
  readonly portable: PortableCapability;

  constructor(source: unknown) {
    const descriptor = captureDescriptor(source);
    exactFields(
      descriptor,
      ["protocol", "reference", "composition", "scope", "methods"],
      ["snapshotStreams"],
    );
    if (
      descriptor.protocol !== PROTOCOL ||
      !validName(descriptor.scope) ||
      (descriptor.composition !== "collection" &&
        descriptor.composition !== "selection" &&
        descriptor.composition !== "decoration")
    ) {
      throw new Error("plugin: invalid capability contract");
    }
    this.portable = new PortableCapability({
      protocol: wire.constants.portableProtocol,
      reference: descriptor.reference,
      methods: descriptor.methods,
    });
    const methods = this.portable.descriptor.methods;
    if (methods.some((method) => !method.target)) {
      throw new Error("plugin: each method requires a concrete target scope");
    }
    const names = descriptor.snapshotStreams ?? [];
    if (!Array.isArray(names)) {
      throw new Error("plugin: invalid snapshot streams");
    }
    const snapshots = new Set<string>();
    for (const name of names) {
      const method = methods.find((method) => method.name === name);
      if (
        !method ||
        method.kind !== "query" ||
        method.stream === undefined ||
        snapshots.has(name)
      ) {
        throw new Error(
          "plugin: snapshot streams must name distinct streaming queries",
        );
      }
      snapshots.add(method.name);
    }
    this.descriptor = Object.freeze({
      protocol: PROTOCOL,
      reference: this.portable.descriptor.reference,
      composition: descriptor.composition,
      scope: descriptor.scope,
      ...(snapshots.size
        ? { snapshotStreams: Object.freeze([...snapshots].sort()) }
        : {}),
      methods,
    });
    this.identity = digestJSON({
      ...this.descriptor,
      methods: this.portable.identityModel.methods,
    });
    Object.freeze(this);
  }
}
