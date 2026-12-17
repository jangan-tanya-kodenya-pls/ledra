import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faLink } from "@fortawesome/free-solid-svg-icons";
import { cn } from "@/lib/format";

export function Logo({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        "flex h-9 w-9 items-center justify-center rounded-xl bg-gradient-to-br from-emerald-500 to-teal-700 text-white shadow-md shadow-emerald-700/25",
        className,
      )}
    >
      <FontAwesomeIcon icon={faLink} className="h-4 w-4 -rotate-45" />
    </span>
  );
}
