import type { Metadata } from "next";
import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { AuditorWorkspace } from "./AuditorWorkspace";

export const metadata: Metadata = { title: "Workspace Auditor" };

export default function AuditorPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat workspace auditor…" className="py-32" />}>
      <AuditorWorkspace />
    </Suspense>
  );
}
