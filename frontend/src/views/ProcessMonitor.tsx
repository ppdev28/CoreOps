import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import {
  ArrowDown,
  ArrowUp,
  Pause,
  Play,
  RefreshCw,
  Search,
} from "lucide-react";
import { Btn, Card } from "../components/ui";
import {
  getProcesses,
  type HostProcess,
  type ProcessSnapshot,
} from "../lib/processes";
import { loadWebSettings } from "../lib/webSettings";
import "../styles/resource-browser.css";

const pageSize = 50;
const states: Record<string, string> = {
  R: "Running",
  S: "Sleeping",
  D: "I/O wait",
  I: "Idle",
  T: "Stopped",
  t: "Tracing stop",
  Z: "Zombie",
  X: "Dead",
};

const columns = [
  ["name", "Process"],
  ["pid", "PID"],
  ["user", "User"],
  ["state", "State"],
  ["threads", "Threads"],
  ["cpuPercent", "CPU"],
  ["memoryBytes", "Memory"],
] as const;
type SortKey = (typeof columns)[number][0];
type ProcessRow = { process: HostProcess; depth: number };
type ProcessSort = { key: SortKey; descending: boolean };

function resourceRows(
  processes: HostProcess[],
  search: string,
  sort: ProcessSort,
  tree: boolean,
): ProcessRow[] {
  const match = (process: HostProcess) =>
    [process.name, process.user, String(process.pid)].some((value) =>
      value.toLowerCase().includes(search),
    );
  const compare = (a: HostProcess, b: HostProcess) => {
    const left = a[sort.key],
      right = b[sort.key];
    if (left === null || right === null)
      return left === right ? a.pid - b.pid : left === null ? 1 : -1;
    const order =
      typeof left === "number" && typeof right === "number"
        ? left - right
        : String(left).localeCompare(String(right));
    return (sort.descending ? -order : order) || a.pid - b.pid;
  };
  if (!tree)
    return processes
      .filter(match)
      .sort(compare)
      .map((process) => ({ process, depth: 0 }));

  const byPID = new Map(processes.map((process) => [process.pid, process]));
  const included = new Set<number>();
  for (const process of processes.filter(match)) {
    let parent: HostProcess | undefined = process;
    while (parent && !included.has(parent.pid)) {
      included.add(parent.pid);
      parent = byPID.get(parent.parentPid);
    }
  }
  const children = new Map<number, HostProcess[]>();
  const top: HostProcess[] = [];
  for (const process of processes) {
    if (!included.has(process.pid)) continue;
    const parent = byPID.get(process.parentPid);
    if (!parent || parent.pid === process.pid || !included.has(parent.pid)) {
      top.push(process);
    } else {
      const siblings = children.get(parent.pid) ?? [];
      siblings.push(process);
      children.set(parent.pid, siblings);
    }
  }
  const result: ProcessRow[] = [];
  const visited = new Set<number>();
  const visit = (group: HostProcess[]) => {
    const stack = group
      .sort(compare)
      .reverse()
      .map((process) => ({
        process,
        depth: 0,
      }));
    while (stack.length) {
      const row = stack.pop()!;
      if (visited.has(row.process.pid)) continue;
      visited.add(row.process.pid);
      result.push(row);
      const descendants = children.get(row.process.pid);
      if (descendants)
        for (const process of descendants.sort(compare).reverse())
          stack.push({ process, depth: row.depth + 1 });
    }
  };
  visit(top);
  // A process may disappear or change parents during a sample.
  visit(
    processes.filter(
      (process) => included.has(process.pid) && !visited.has(process.pid),
    ),
  );
  return result;
}

function percent(value: number | null) {
  return value == null ? "—" : `${value.toFixed(1)}%`;
}

function memory(bytes: number | null) {
  if (bytes == null) return "—";
  if (bytes < 1024 ** 2) return `${(bytes / 1024).toFixed(0)} KiB`;
  if (bytes < 1024 ** 3) return `${(bytes / 1024 ** 2).toFixed(1)} MiB`;
  return `${(bytes / 1024 ** 3).toFixed(2)} GiB`;
}

export default function ProcessMonitor() {
  const [settings] = useState(loadWebSettings);
  const [live, setLive] = useState(settings.autoRefresh);
  const [snapshot, setSnapshot] = useState<ProcessSnapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [search, setSearch] = useState("");
  const [sort, setSort] = useState<ProcessSort>({
    key: "cpuPercent",
    descending: true,
  });
  const [tree, setTree] = useState(false);
  const [page, setPage] = useState(0);
  const pending = useRef<AbortController | null>(null);

  const refresh = useCallback(async () => {
    if (pending.current) return;
    const controller = new AbortController();
    pending.current = controller;
    setLoading(true);
    try {
      const data = await getProcesses(controller.signal);
      if (!controller.signal.aborted) {
        setSnapshot(data);
        setError("");
      }
    } catch (issue) {
      if (!controller.signal.aborted)
        setError(
          issue instanceof Error ? issue.message : "Unable to load processes.",
        );
    } finally {
      if (pending.current === controller) {
        pending.current = null;
        setLoading(false);
      }
    }
  }, []);
  useEffect(() => {
    void refresh();
    return () => {
      pending.current?.abort();
      pending.current = null;
    };
  }, [refresh]);
  useEffect(() => {
    if (!live) return;
    const timer = window.setInterval(() => {
      if (!document.hidden) void refresh();
    }, settings.refreshSeconds * 1000);
    return () => window.clearInterval(timer);
  }, [live, refresh, settings.refreshSeconds]);

  const rows = useMemo(
    () =>
      resourceRows(
        snapshot?.processes ?? [],
        search.trim().toLowerCase(),
        sort,
        tree,
      ),
    [snapshot, search, sort, tree],
  );
  const lastPage = Math.max(0, Math.ceil(rows.length / pageSize) - 1);
  const currentPage = Math.min(page, lastPage);

  return (
    <section
      className="resource-view processes"
      aria-labelledby="processes-title"
    >
      <div className="resource-heading">
        <div>
          <h1 id="processes-title">Processes</h1>
          <p>CPU and resident memory used by Linux processes on this host.</p>
        </div>
        <div className="resource-actions">
          <Btn
            icon={<RefreshCw size={14} />}
            onClick={() => void refresh()}
            disabled={loading}
          >
            Refresh
          </Btn>
          <Btn
            variant="ghost"
            icon={live ? <Pause size={14} /> : <Play size={14} />}
            onClick={() => {
              if (!live) void refresh();
              setLive(!live);
            }}
          >
            {live ? "Pause" : "Resume"}
          </Btn>
        </div>
      </div>
      {snapshot && (
        <div
          className="resource-summary"
          data-layout="summary"
          data-columns="3"
        >
          <Card className="resource-stat">
            <span>Host CPU</span>
            <strong>{percent(snapshot.cpuPercent)}</strong>
          </Card>
          <Card className="resource-stat">
            <span>Host memory</span>
            <strong>{memory(snapshot.memory?.usedBytes ?? null)}</strong>
            <span>
              {snapshot.memory
                ? `of ${memory(snapshot.memory.totalBytes)}`
                : "Unavailable"}
            </span>
          </Card>
          <Card className="resource-stat">
            <span>Visible processes</span>
            <strong>{snapshot.processes.length.toLocaleString()}</strong>
          </Card>
        </div>
      )}
      <Card>
        <div className="resource-toolbar">
          <label className="resource-search">
            <Search size={16} aria-hidden />
            <input
              type="search"
              aria-label="Filter processes"
              placeholder="Filter by process, PID or user"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setPage(0);
              }}
            />
          </label>
          <label className="resource-check">
            <input
              type="checkbox"
              checked={tree}
              onChange={(event) => {
                setTree(event.target.checked);
                setPage(0);
              }}
            />
            Process tree
          </label>
        </div>
        {error && (
          <p className="resource-notice resource-error" role="alert">
            {error}
          </p>
        )}
        {snapshot?.partial && (
          <p className="resource-notice">
            Some processes could not be collected.
          </p>
        )}
        {snapshot && rows.length > 0 ? (
          <div
            className="resource-table-scroll"
            tabIndex={0}
            role="region"
            aria-label="Process list"
          >
            <table className="resource-table process-table">
              <thead>
                <tr>
                  {columns.map(([key, label]) => (
                    <th
                      key={key}
                      scope="col"
                      aria-sort={
                        sort.key === key
                          ? sort.descending
                            ? "descending"
                            : "ascending"
                          : undefined
                      }
                    >
                      <button
                        type="button"
                        onClick={() => {
                          setSort({
                            key,
                            descending:
                              sort.key === key
                                ? !sort.descending
                                : key === "cpuPercent" ||
                                  key === "memoryBytes" ||
                                  key === "threads",
                          });
                          setPage(0);
                        }}
                      >
                        {label}
                        {sort.key === key &&
                          (sort.descending ? (
                            <ArrowDown size={12} />
                          ) : (
                            <ArrowUp size={12} />
                          ))}
                      </button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows
                  .slice(currentPage * pageSize, (currentPage + 1) * pageSize)
                  .map(({ process, depth }) => (
                    <tr key={`${process.pid}:${process.startTicks}`}>
                      <th
                        scope="row"
                        title={
                          depth ? `Parent PID ${process.parentPid}` : undefined
                        }
                      >
                        <span
                          className="process-name"
                          style={{
                            paddingInlineStart: Math.min(depth, 8) * 12,
                          }}
                        >
                          {depth > 0 && <span aria-hidden>↳ </span>}
                          {process.name}
                        </span>
                        <small className="process-mobile-detail">
                          {[
                            process.user,
                            states[process.state] ?? process.state,
                            `${process.threads} threads`,
                          ]
                            .filter(Boolean)
                            .join(" · ")}
                        </small>
                      </th>
                      <td className="resource-mono">{process.pid}</td>
                      <td>{process.user || "—"}</td>
                      <td>{states[process.state] ?? process.state}</td>
                      <td className="resource-mono">{process.threads}</td>
                      <td className="resource-mono">
                        <div className="process-measure">
                          {process.cpuPercent !== null && (
                            <meter
                              min={0}
                              max={100}
                              value={process.cpuPercent}
                              aria-label="Share of host CPU"
                            />
                          )}
                          {percent(process.cpuPercent)}
                        </div>
                      </td>
                      <td className="resource-mono">
                        <div className="process-measure">
                          {memory(process.memoryBytes)}
                          {process.memoryPercent !== null && (
                            <small>{percent(process.memoryPercent)}</small>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
              </tbody>
            </table>
          </div>
        ) : (
          !error && (
            <p className="resource-notice" role="status">
              {snapshot
                ? "No processes match this filter."
                : "Sampling host processes…"}
            </p>
          )
        )}
        {snapshot && (
          <div className="resource-footer">
            <span>
              {snapshot.processes.length > 0 &&
                `${rows.length ? currentPage * pageSize + 1 : 0}–${Math.min((currentPage + 1) * pageSize, rows.length)} of ${rows.length} · `}
              Sampled at {new Date(snapshot.timestamp).toLocaleTimeString()}
            </span>
            {lastPage > 0 && (
              <div className="resource-actions">
                <Btn
                  variant="ghost"
                  size="sm"
                  disabled={currentPage === 0}
                  onClick={() => setPage(currentPage - 1)}
                >
                  Previous
                </Btn>
                <Btn
                  variant="ghost"
                  size="sm"
                  disabled={currentPage >= lastPage}
                  onClick={() => setPage(currentPage + 1)}
                >
                  Next
                </Btn>
              </div>
            )}
          </div>
        )}
      </Card>
    </section>
  );
}
