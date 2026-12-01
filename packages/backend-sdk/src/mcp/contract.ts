import {
  Capability as PortableCapability,
  digestJSON,
  exactFields,
  type MethodDescriptor,
} from "@frame/sdk/node";
import { freezeJSON } from "@frame/sdk/json";
import { validName } from "@frame/sdk";
import wire from "./protocol.generated.json";

export type { MethodDescriptor } from "@frame/sdk/node";
export type Method = ReturnType<PortableCapability["method"]>;
export const PROTOCOL = wire.constants.protocol;

export function assertProtocol(params: Record<string, unknown>): void {
  if (params.protocol !== PROTOCOL)
    throw new Error("plugin: current backend protocol is required");
}

export interface CapabilityDescriptor {
  readonly protocol: string;
  readonly reference: string;
  readonly composition: "collection" | "selection" | "decoration";
  readonly scope: string;
  readonly methods: readonly MethodDescriptor[];
}

export function validCommand(value: unknown): value is string {
  return (
    typeof value === "string" &&
    value.length > 0 &&
    !/\p{Surrogate}/u.test(value) &&
    [...value].length <= wire.limits.maxCommandIDCharacters
  );
}

export function declareMethod(source: unknown): Method {
  const descriptor: unknown = freezeJSON(source);
  if (
    descriptor === null ||
    typeof descriptor !== "object" ||
    !("name" in descriptor) ||
    typeof descriptor.name !== "string"
  )
    throw new Error("plugin: method contract requires a name");
  return new PortableCapability({
    protocol: wire.constants.portableProtocol,
    reference: descriptor.name,
    methods: [descriptor as MethodDescriptor],
  }).method(descriptor.name);
}

export class Capability {
  readonly descriptor: CapabilityDescriptor;
  readonly identity: string;
  readonly portable: PortableCapability;

  constructor(source: unknown) {
    const descriptor: unknown = freezeJSON(source);
    exactFields(descriptor, [
      "protocol",
      "reference",
      "composition",
      "scope",
      "methods",
    ]);
    if (
      descriptor.protocol !== PROTOCOL ||
      !validName(descriptor.reference) ||
      !validName(descriptor.scope) ||
      !Array.isArray(descriptor.methods) ||
      (descriptor.composition !== "collection" &&
        descriptor.composition !== "selection" &&
        descriptor.composition !== "decoration")
    )
      throw new Error("plugin: invalid capability contract");
    this.portable = new PortableCapability({
      protocol: wire.constants.portableProtocol,
      reference: descriptor.reference,
      methods: descriptor.methods,
    });
    const methods = this.portable.descriptor.methods;
    this.descriptor = Object.freeze({
      protocol: PROTOCOL,
      reference: this.portable.descriptor.reference,
      composition: descriptor.composition,
      scope: descriptor.scope,
      methods,
    });
    this.identity = digestJSON({
      ...this.descriptor,
      methods: methods.map((method) => ({ ...method, description: "" })),
    });
    Object.freeze(this);
  }
}
