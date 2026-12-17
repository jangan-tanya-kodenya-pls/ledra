import type { Metadata } from "next";
import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { ProjectsView } from "./ProjectsView";

export const metadata: Metadata = { title: "Daftar Proyek" };

export default function ProjectsPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat daftar proyek…" className="py-32" />}>
      <ProjectsView />
    </Suspense>
  );
}
