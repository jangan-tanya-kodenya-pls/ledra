import type { Metadata } from "next";
import { NewProjectView } from "./NewProjectView";

export const metadata: Metadata = { title: "Proyek Baru" };

export default function NewProjectPage() {
  return <NewProjectView />;
}
