import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { PaymentDetail } from "./PaymentDetail";

export default function PaymentPage() {
  return (
    <Suspense fallback={<LoadingState label="Memuat pembayaran…" className="py-32" />}>
      <PaymentDetail />
    </Suspense>
  );
}
