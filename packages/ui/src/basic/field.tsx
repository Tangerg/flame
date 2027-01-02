import { Field as BaseField } from "@base-ui/react/field";
import {
  createContext,
  use,
  type ComponentPropsWithRef,
  type ReactElement,
} from "react";
import { FORM_FIELD } from "./form-attempt";

const InField = createContext(false);

export interface FieldProps extends ComponentPropsWithRef<"div"> {
  /** Marks the control inside as one to correct. */
  invalid?: boolean;
}

function FieldRoot(props: FieldProps) {
  return (
    <InField value>
      <BaseField.Root {...FORM_FIELD} {...props} />
    </InField>
  );
}

interface PartProps {
  children: ReactElement;
}

// A native label would also press the control: a select would open.
function FieldLabel({ children }: PartProps) {
  return <BaseField.Label nativeLabel={false} render={children} />;
}

function FieldDescription({ children }: PartProps) {
  return <BaseField.Description render={children} />;
}

function FieldError({ children }: PartProps) {
  return <BaseField.Error match render={children} />;
}

/** One of several choices in a field, whose label names them all and not each of them. */
export function FieldOption({ children }: PartProps) {
  return use(InField) ? <BaseField.Item render={children} /> : children;
}

/**
 * Its label names the control inside and its messages describe it. Each part
 * holds the element that says so, in the look of the caller.
 */
export const Field = Object.assign(FieldRoot, {
  Label: FieldLabel,
  Description: FieldDescription,
  Error: FieldError,
});
