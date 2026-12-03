import { request } from "../shared/api/client";
import type { HostOverview } from "./types";

export interface HostProcess {
  pid: number;
  parentPid: number;
  startTicks: string;
  name: string;
  state: string;
  user: string;
  threads: number;
  cpuPercent: number | null;
  memoryPercent: number | null;
  memoryBytes: number | null;
}

export interface ProcessSnapshot {
  timestamp: string;
  intervalMillis: number;
  cpuPercent: number | null;
  memory: HostOverview["memory"] | null;
  processes: HostProcess[];
  partial: boolean;
}

export function getProcesses(signal: AbortSignal) {
  return request<ProcessSnapshot>("/monitoring/processes", {
    signal,
    cache: "no-store",
  });
}
