import { bindOperations, type OperationContext } from "@flame/component-sdk";
import {
  CAPABILITY_JSON,
  type MethodInputs,
  type MethodOutputs,
} from "../package/io.github.tangerg.flame/contracts/methods.generated";

/** The methods of the installed console that the view belongs to. */
export function consoleOperations(context: OperationContext) {
  if (!context.binding) {
    throw new Error("The workspace console requires its own contribution");
  }
  return bindOperations<MethodInputs, MethodOutputs>(context, CAPABILITY_JSON, {
    scope: "installation",
    reference: context.binding.installationId,
  });
}
