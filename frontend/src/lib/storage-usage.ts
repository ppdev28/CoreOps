import { request } from "../shared/api/client";

export interface DiskUsageNode {
  id: number;
  name: string;
  bytes: number;
  directory: boolean;
  childCount: number;
  incomplete: boolean;
  countedElsewhere?: boolean;
}

export interface DiskUsageBranch {
  snapshot: string;
  path: string;
  scannedAt: string;
  node: DiskUsageNode;
  entries: DiskUsageNode[];
  offset: number;
  visited: number;
  limited: boolean;
}

export function scanDiskUsage(path: string, signal: AbortSignal) {
  const query = new URLSearchParams({ path });
  return request<DiskUsageBranch>(`/storage/usage?${query}`, {
    signal,
    cache: "no-store",
  });
}

export function getDiskUsageBranch(
  snapshot: string,
  node: number,
  offset: number,
  signal: AbortSignal,
) {
  const query = new URLSearchParams({
    node: String(node),
    offset: String(offset),
  });
  return request<DiskUsageBranch>(
    `/storage/usage/${encodeURIComponent(snapshot)}?${query}`,
    { signal, cache: "no-store" },
  );
}
