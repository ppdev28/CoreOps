import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronRight, File, Folder, HardDrive, X } from "lucide-react";
import { Btn, Card } from "../components/ui";
import {
  getDiskUsageBranch,
  scanDiskUsage,
  type DiskUsageBranch,
  type DiskUsageNode,
} from "../lib/storage-usage";
import "../styles/resource-browser.css";

function allocatedBytes(bytes: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit++;
  }
  return `${bytes.toFixed(unit > 0 && bytes < 100 ? 1 : 0)} ${units[unit]}`;
}

function UsageEntry({
  entry,
  snapshot,
  parentBytes,
  depth,
}: {
  entry: DiskUsageNode;
  snapshot: string;
  parentBytes: number;
  depth: number;
}) {
  const [expanded, setExpanded] = useState(false);
  const canExpand = entry.directory && entry.childCount > 0;
  const share = parentBytes
    ? Math.min(100, (100 * entry.bytes) / parentBytes)
    : 0;
  return (
    <li>
      <div
        className="disk-usage-row"
        style={{ paddingInlineStart: 12 + Math.min(depth, 7) * 14 }}
      >
        {canExpand ? (
          <button
            type="button"
            className="disk-usage-entry"
            aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}
          >
            <ChevronRight
              className="disk-usage-chevron"
              size={14}
              aria-hidden
            />
            <Folder size={16} aria-hidden />
            <span title={entry.name}>{entry.name}</span>
          </button>
        ) : (
          <div className="disk-usage-entry disk-usage-leaf">
            {entry.directory ? (
              <Folder size={16} aria-hidden />
            ) : (
              <File size={16} aria-hidden />
            )}
            <span title={entry.name}>{entry.name}</span>
          </div>
        )}
        <meter
          className="disk-usage-meter"
          min={0}
          max={100}
          value={share}
          aria-label="Share of parent directory usage"
        />
        <span className="disk-usage-size resource-mono">
          {allocatedBytes(entry.bytes)}
          {entry.incomplete && <small>Partial</small>}
          {entry.countedElsewhere && <small>Hard link</small>}
        </span>
      </div>
      {expanded && (
        <UsageChildren snapshot={snapshot} folder={entry} depth={depth + 1} />
      )}
    </li>
  );
}

function UsageChildren({
  snapshot,
  folder,
  depth,
  initial,
}: {
  snapshot: string;
  folder: DiskUsageNode;
  depth: number;
  initial?: DiskUsageNode[];
}) {
  const [entries, setEntries] = useState(initial ?? []);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);
  const load = useCallback(
    async (offset: number) => {
      if (pending.current) return;
      const controller = new AbortController();
      pending.current = controller;
      setLoading(true);
      setError("");
      try {
        const page = await getDiskUsageBranch(
          snapshot,
          folder.id,
          offset,
          controller.signal,
        );
        if (!controller.signal.aborted)
          setEntries((stored) => [
            ...stored.slice(0, page.offset),
            ...page.entries,
          ]);
      } catch (issue) {
        if (!controller.signal.aborted)
          setError(
            issue instanceof Error
              ? issue.message
              : "Unable to load this directory.",
          );
      } finally {
        if (pending.current === controller) {
          pending.current = null;
          setLoading(false);
        }
      }
    },
    [folder.id, snapshot],
  );
  useEffect(() => {
    if (initial === undefined) void load(0);
    return () => {
      pending.current?.abort();
      pending.current = null;
    };
  }, [initial, load]);

  return (
    <>
      {entries.length > 0 && (
        <ul
          className="disk-usage-list"
          aria-label={`Contents of ${folder.name}`}
        >
          {entries.map((entry) => (
            <UsageEntry
              key={entry.id}
              entry={entry}
              parentBytes={folder.bytes}
              snapshot={snapshot}
              depth={depth}
            />
          ))}
        </ul>
      )}
      {error && (
        <p className="resource-notice resource-error" role="alert">
          {error}
        </p>
      )}
      {loading && (
        <p className="resource-notice" role="status">
          Loading directory…
        </p>
      )}
      {!loading && entries.length < folder.childCount && (
        <div className="resource-notice">
          <Btn
            size="sm"
            variant="ghost"
            onClick={() => void load(entries.length)}
          >
            {error ? "Retry directory" : `Show more in ${folder.name}`}
          </Btn>
        </div>
      )}
    </>
  );
}

export default function DiskUsageTree({ mounts }: { mounts: string[] }) {
  const [path, setPath] = useState("/");
  const [scanning, setScanning] = useState(false);
  const [result, setResult] = useState<DiskUsageBranch | null>(null);
  const [error, setError] = useState("");
  const pending = useRef<AbortController | null>(null);

  useEffect(() => () => pending.current?.abort(), []);
  async function scan() {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setScanning(true);
    setError("");
    try {
      const data = await scanDiskUsage(path || "/", controller.signal);
      if (!controller.signal.aborted) setResult(data);
    } catch (issue) {
      if (!controller.signal.aborted)
        setError(
          issue instanceof Error
            ? issue.message
            : "Unable to scan this directory.",
        );
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        setScanning(false);
      }
    }
  }
  function cancel() {
    pending.current?.abort();
    pending.current = null;
    setScanning(false);
  }

  return (
    <section className="disk-usage" aria-labelledby="usage-title">
      <Card>
        <div className="resource-heading disk-usage-heading">
          <div>
            <h2 id="usage-title">Disk usage tree</h2>
            <p>
              Find which files and folders use the most space on a mounted
              filesystem.
            </p>
          </div>
        </div>
        <form
          className="resource-toolbar"
          onSubmit={(event) => {
            event.preventDefault();
            void scan();
          }}
        >
          <label className="resource-search">
            <HardDrive size={16} aria-hidden />
            <input
              aria-label="Directory to scan"
              list="usage-mounts"
              value={path}
              onChange={(event) => setPath(event.target.value)}
            />
            <datalist id="usage-mounts">
              {[...new Set(mounts)].map((mount) => (
                <option value={mount} key={mount} />
              ))}
            </datalist>
          </label>
          <Btn type="submit" disabled={scanning}>
            {scanning ? "Scanning…" : "Scan directory"}
          </Btn>
          {scanning && (
            <Btn
              type="button"
              variant="ghost"
              icon={<X size={14} />}
              onClick={cancel}
            >
              Cancel
            </Btn>
          )}
        </form>
        {scanning && (
          <p className="resource-notice" role="status">
            Measuring allocated space…
          </p>
        )}
        {error && (
          <p className="resource-notice resource-error" role="alert">
            {error}
          </p>
        )}
        {result && (
          <div key={result.snapshot}>
            <div className="disk-usage-root">
              <strong className="resource-mono">{result.path}</strong>
              <span className="resource-mono">
                {allocatedBytes(result.node.bytes)} allocated
              </span>
            </div>
            {result.node.incomplete && (
              <p className="resource-notice" role="status">
                {result.limited
                  ? "Scan reached its limit. Sizes are lower bounds. Scan a smaller directory to inspect it fully."
                  : "Some entries were unavailable during the scan. Reported sizes may be incomplete."}
              </p>
            )}
            {result.node.childCount > 0 ? (
              <UsageChildren
                snapshot={result.snapshot}
                folder={result.node}
                depth={0}
                initial={result.entries}
              />
            ) : (
              <p className="resource-notice">
                No files or folders were found on this filesystem in the
                selected directory.
              </p>
            )}
            <div className="resource-footer">
              {result.visited.toLocaleString()} entries checked ·{" "}
              {new Date(result.scannedAt).toLocaleTimeString()}
            </div>
          </div>
        )}
      </Card>
    </section>
  );
}
