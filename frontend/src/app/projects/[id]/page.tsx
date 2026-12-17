import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { ProjectDetail } from "./ProjectDetail";

export default function ProjectPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat proyek…" className="py-32" />}>
      <ProjectDetail />
    </Suspense>
  );
}
