import { Suspense } from "react";
import { LoadingState } from "@/components/ui/feedback";
import { PublicProject } from "./PublicProject";

export default function PublicProjectPage() {
  return (
    <Suspense fallback={<LoadingState className="py-32" />}>
      <PublicProject />
    </Suspense>
  );
}
