import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { PublicProject } from "@/app/p/[id]/PublicProject";

export default function PublicSummaryPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat ringkasan publik…" className="py-32" />}>
      <PublicProject />
    </Suspense>
  );
}
