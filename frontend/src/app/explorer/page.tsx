import type { Metadata } from "next";
import { ExplorerView } from "./ExplorerView";

export const metadata: Metadata = { title: "Block Explorer" };

export default function ExplorerPage() {
  return <ExplorerView />;
}
