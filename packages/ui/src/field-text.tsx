import { Field as BaseField } from "@base-ui/react/field";
import {
  createContext,
  use,
  type ComponentPropsWithRef,
  type ElementType,
  type ReactNode,
} from "react";
import { clsx } from "clsx";
import { composeClassName } from "./class-name";
import { descriptionVariants } from "./styles/components/description.styles";
import { fieldErrorVariants } from "./styles/components/field-error.styles";
import { headerVariants } from "./styles/components/header.styles";
import {
  labelVariants,
  type LabelVariants,
} from "./styles/components/label.styles";

interface FieldParts {
  Label: ElementType;
  Description?: ElementType;
}

/** Set by field roots so their text parts label and describe the control through Base UI. */
export const FieldContext = createContext<FieldParts | null>(null);

export const BASE_FIELD: FieldParts = {
  Label: BaseField.Label,
  Description: BaseField.Description,
};

/** Set by grouping parts whose heading labels the group, such as menu and list box sections. */
export const HeaderContext = createContext<
  ((props: ComponentPropsWithRef<"div">) => ReactNode) | null
>(null);

export interface LabelProps
  extends ComponentPropsWithRef<"label">,
    LabelVariants {}

export function Label({
  className,
  isDisabled,
  isInvalid,
  isRequired,
  ...props
}: LabelProps) {
  const FieldLabel = use(FieldContext)?.Label;
  const classes = labelVariants({ isDisabled, isInvalid, isRequired });
  if (FieldLabel)
    return (
      <FieldLabel
        data-slot="label"
        {...props}
        className={composeClassName(classes, className)}
      />
    );
  return (
    <span
      data-slot="label"
      {...(props as ComponentPropsWithRef<"span">)}
      className={clsx(classes, className)}
    />
  );
}

export function Description({
  className,
  ...props
}: ComponentPropsWithRef<"p">) {
  const FieldDescription = use(FieldContext)?.Description;
  const classes = descriptionVariants();
  if (FieldDescription)
    return (
      <FieldDescription
        data-slot="description"
        {...props}
        className={composeClassName(classes, className)}
      />
    );
  return (
    <span
      data-slot="description"
      {...(props as ComponentPropsWithRef<"span">)}
      className={clsx(classes, className)}
    />
  );
}

export function FieldError({
  className,
  ...props
}: ComponentPropsWithRef<typeof BaseField.Error>) {
  return (
    <BaseField.Error
      data-slot="field-error"
      data-visible=""
      {...props}
      className={composeClassName(fieldErrorVariants(), className)}
    />
  );
}

export function Header({ className, ...props }: ComponentPropsWithRef<"div">) {
  const GroupLabel = use(HeaderContext);
  const classes = clsx(headerVariants(), className);
  if (GroupLabel)
    return <GroupLabel data-slot="header" {...props} className={classes} />;
  return (
    <header
      data-slot="header"
      {...(props as ComponentPropsWithRef<"header">)}
      className={classes}
    />
  );
}
