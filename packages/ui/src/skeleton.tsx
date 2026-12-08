import type { ComponentPropsWithRef } from "react";
import { clsx } from "clsx";
import {
  skeletonVariants,
  type SkeletonVariants,
} from "./styles/components/skeleton.styles";

export interface SkeletonProps extends ComponentPropsWithRef<"div">, SkeletonVariants {}

export function Skeleton({ className, animationType, ...props }: SkeletonProps) {
  return (
    <div
      aria-hidden="true"
      data-slot="skeleton"
      {...props}
      className={clsx(skeletonVariants({ animationType }), className)}
    />
  );
}
