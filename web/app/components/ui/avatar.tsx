import type { ReactNode } from "react";
import { cn } from "../../lib/utils";

export function Avatar({
  className,
  children,
  src,
}: {
  className?: string;
  children: ReactNode;
  src?: string;
}) {
  return (
    <div
      className={cn(
        "inline-flex h-10 w-10 shrink-0 select-none items-center justify-center overflow-hidden rounded-full bg-secondary text-sm font-semibold text-secondary-foreground",
        className
      )}
    >
      {src ? <img src={src} alt="" className="h-full w-full object-cover" /> : children}
    </div>
  );
}
