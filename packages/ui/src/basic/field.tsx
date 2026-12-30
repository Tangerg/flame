import { Field as BaseField } from "@base-ui/react/field";
import {
  createContext,
  use,
  type ComponentPropsWithRef,
  type ReactElement,
} from "react";
import { FORM_FIELD } from "./form-attempt";

const InField = createContext(false);

function FieldRoot(props: ComponentPropsWithRef<typeof BaseField.Root>) {
  return (
    <InField value>
      <BaseField.Root {...FORM_FIELD} {...props} />
    </InField>
  );
}

// A native label would also press the control: a select would open.
function FieldLabel(props: ComponentPropsWithRef<typeof BaseField.Label>) {
  return <BaseField.Label nativeLabel={false} render={<span />} {...props} />;
}

function FieldError(props: ComponentPropsWithRef<typeof BaseField.Error>) {
  return <BaseField.Error match {...props} />;
}

/** One of several choices in a field, whose label names them all and not each of them. */
export function FieldOption({ children }: { children: ReactElement }) {
  return use(InField) ? <BaseField.Item render={children} /> : children;
}

/**
 * Its label names the control inside and its messages describe it. The looks are the caller's.
 */
export const Field = Object.assign(FieldRoot, {
  Label: FieldLabel,
  Description: BaseField.Description,
  Error: FieldError,
});
