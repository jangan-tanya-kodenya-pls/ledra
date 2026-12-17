import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faLandmark } from "@fortawesome/free-solid-svg-icons";
import { cn } from "@/lib/format";

export function Logo({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        "flex h-9 w-9 items-center justify-center rounded-lg bg-[#0369A1] text-white",
        className,
      )}
    >
      <FontAwesomeIcon icon={faLandmark} className="h-4 w-4" />
    </span>
  );
}
