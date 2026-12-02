import { request } from "../shared/api/client";

export interface FileShare {
  id: string;
  name: string;
  size: number;
  url: string;
  expiresAt: string;
}
export interface ShareStatus {
  ready: boolean;
  reason?: string;
  shares: FileShare[];
}

export function listShares(signal?: AbortSignal) {
  return request<ShareStatus>("/shares", { signal, cache: "no-store" });
}

export function createShare(path: string, version: string, expiresIn: number) {
  return request<FileShare>("/shares", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ path, version, expiresIn }),
  });
}

export function revokeShare(id: string) {
  return request<void>(`/shares/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}
