import Image from "next/image";

/** Hexagon mark only (square). */
export function Logo({ className }: { className?: string }) {
  return (
    <Image src="/logo-mark.webp" alt="Ledra" width={512} height={512} className={className ?? "h-9 w-9"} />
  );
}

/** Mark + "Ledra" wordmark (horizontal). Size it with a height class. */
export function LogoFull({ className }: { className?: string }) {
  return (
    <Image src="/logo-full.webp" alt="Ledra" width={1988} height={756} priority className={className ?? "h-10 w-auto"} />
  );
}
