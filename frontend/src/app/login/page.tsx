import type { Metadata } from "next";
import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { LoginForm } from "./LoginForm";

export const metadata: Metadata = { title: "Masuk Petugas" };

export default function LoginPage() {
  return (
    <Suspense fallback={<LoadingState />}>
      <LoginForm />
    </Suspense>
  );
}
