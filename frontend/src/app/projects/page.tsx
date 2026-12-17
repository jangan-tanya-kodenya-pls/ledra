import type { Metadata } from "next";
import { ProjectsView } from "./ProjectsView";

export const metadata: Metadata = { title: "Daftar Proyek" };

export default function ProjectsPage() {
  return <ProjectsView />;
}
