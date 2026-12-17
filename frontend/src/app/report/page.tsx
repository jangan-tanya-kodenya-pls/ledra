import type { Metadata } from "next";
import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { ReportForm } from "./ReportForm";

export const metadata: Metadata = { title: "Laporan Warga" };

export default function ReportPage() {
  return (
    <Suspense fallback={<LoadingState />}>
      <ReportForm />
    </Suspense>
  );
}
