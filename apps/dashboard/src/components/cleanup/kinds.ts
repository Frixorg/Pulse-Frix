import type { AuditCategory } from "@/api/types";

export type Kind = "stopped" | "left" | "unused" | "twice";
export const KINDS: { id: Kind; label: string; of: AuditCategory[]; tone: number; icon: string }[] = [
  { id: "stopped", label: "Turned off", of: ["stopped"], tone: 1, icon: "M12 4v7M7.5 6.8a7 7 0 1 0 9 0" },
  { id: "left", label: "Left behind", of: ["orphaned"], tone: 3, icon: "M4.5 8.5 12 4.5l7.5 4v7.5L12 20l-7.5-4zM4.5 8.5 12 12.5l7.5-4M12 12.5V20" },
  { id: "unused", label: "Seems unused", of: ["unrouted", "idle", "unreferenced"], tone: 4, icon: "M19 14.5A7.5 7.5 0 1 1 9.5 5a6 6 0 0 0 9.5 9.5z" },
  { id: "twice", label: "Double", of: ["duplicate"], tone: 2, icon: "M9 9h10v10H9zM15 9V5H5v10h4" },
];

export interface Item {
  id: string;
  name: string;
  kind: Kind;
  tone: number;
  icon: string;
  sure: 1 | 2 | 3;
  disk: number;
  memory: number;
  evidence: string[];
  advice: string;
  container?: boolean;
}
