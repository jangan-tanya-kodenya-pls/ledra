import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { TxDetail } from "./TxDetail";

export default function TxPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat transaksi…" className="py-32" />}>
      <TxDetail />
    </Suspense>
  );
}
