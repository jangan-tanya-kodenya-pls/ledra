import type { Metadata } from "next";
import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { AdminWorkspace } from "./AdminWorkspace";

export const metadata: Metadata = { title: "Workspace Admin" };

export default function AdminPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat workspace admin…" className="py-32" />}>
      <AdminWorkspace />
    </Suspense>
  );
}
