import type { Metadata } from "next";
import { VerifyView } from "./VerifyView";

export const metadata: Metadata = { title: "Verifikasi Dokumen" };

export default function VerifyPage() {
  return <VerifyView />;
}
