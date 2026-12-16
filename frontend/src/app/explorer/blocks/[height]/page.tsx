import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { BlockDetail } from "./BlockDetail";

export default function BlockPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat block…" className="py-32" />}>
      <BlockDetail />
    </Suspense>
  );
}
