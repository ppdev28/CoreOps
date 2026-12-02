import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowUp, Copy, File, Folder, Link2, RefreshCw, X } from "lucide-react";
import {
  fileSize,
  listFiles,
  type FileListing,
  type ServerFile,
} from "../lib/files";
import {
  createShare,
  listShares,
  revokeShare,
  type ShareStatus,
} from "../lib/shares";
import type { ConfirmDialog } from "../lib/types";
import "../styles/shares.css";

const errorText = (error: unknown) =>
  error instanceof Error
    ? error.message
    : "The request could not be completed.";

export default function SharesView({
  initialFile,
  onConfirm,
}: {
  initialFile: ServerFile | null;
  onConfirm: (dialog: ConfirmDialog) => void;
}) {
  const [status, setStatus] = useState<ShareStatus | null>(null);
  const [statusError, setStatusError] = useState("");
  const [feedback, setFeedback] = useState("");
  const [mutationError, setMutationError] = useState("");
  const [pending, setPending] = useState(false);
  const [selected, setSelected] = useState<ServerFile | null>(initialFile);
  const [expiry, setExpiry] = useState(3600);
  const statusRequest = useRef<AbortController | null>(null);
  const mutating = useRef(false);

  const refresh = useCallback(async () => {
    statusRequest.current?.abort();
    const controller = new AbortController();
    statusRequest.current = controller;
    try {
      const current = await listShares(controller.signal);
      if (!controller.signal.aborted) {
        setStatus(current);
        setStatusError("");
      }
    } catch (error) {
      if (!controller.signal.aborted) setStatusError(errorText(error));
    }
  }, []);
  const hasLinks = !!status?.shares.length;
  useEffect(() => {
    void refresh();
    return () => statusRequest.current?.abort();
  }, [refresh]);
  useEffect(() => {
    if (!hasLinks) return;
    const timer = window.setInterval(() => {
      if (!mutating.current) void refresh();
    }, 10000);
    return () => window.clearInterval(timer);
  }, [hasLinks, refresh]);

  async function mutate(action: () => Promise<void>) {
    if (mutating.current) return;
    mutating.current = true;
    setPending(true);
    setFeedback("");
    setMutationError("");
    try {
      await action();
    } catch (error) {
      setMutationError(errorText(error));
    } finally {
      await refresh();
      mutating.current = false;
      setPending(false);
    }
  }

  return (
    <div className="shares-view">
      <header className="shares-heading">
        <div>
          <h1>
            <Link2 size={24} /> File sharing
          </h1>
          <p>
            Share files from this server over the internet with Tailscale
            Funnel.
          </p>
        </div>
        <button type="button" onClick={() => void refresh()} disabled={pending}>
          <RefreshCw size={16} /> Refresh
        </button>
      </header>
      {statusError && (
        <p className="shares-error" role="alert">
          {statusError} The list may be out of date.
        </p>
      )}
      {!status && !statusError && (
        <p role="status">Checking Tailscale Funnel…</p>
      )}
      {status && !status.ready && (
        <p className="shares-note" role="status">
          {status.reason}
        </p>
      )}
      {mutationError && (
        <p className="shares-error" role="alert">
          {mutationError}
        </p>
      )}
      {feedback && (
        <p className="shares-note" role="status">
          {feedback}
        </p>
      )}

      <div className="shares-layout">
        <section className="shares-panel" aria-labelledby="share-new">
          <h2 id="share-new">Create public link</h2>
          <p>
            Anyone with the link can download a copy of the selected file until
            it expires or you revoke it.
          </p>
          {selected ? (
            <div className="shares-selected">
              <div>
                <strong>{selected.name}</strong>
                <div className="shares-meta">
                  {selected.path} · {fileSize(selected.size)}
                </div>
              </div>
              <button
                type="button"
                onClick={() => setSelected(null)}
                disabled={pending}
              >
                Change file
              </button>
            </div>
          ) : (
            <ShareFilePicker onSelect={setSelected} />
          )}
          <div className="shares-actions">
            <label>
              Expires after
              <select
                value={expiry}
                disabled={pending}
                onChange={(event) => setExpiry(Number(event.target.value))}
              >
                <option value={300}>5 minutes</option>
                <option value={900}>15 minutes</option>
                <option value={3600}>1 hour</option>
                <option value={28800}>8 hours</option>
                <option value={86400}>24 hours</option>
              </select>
            </label>
            <button
              type="button"
              className="shares-primary"
              disabled={
                !selected?.version || !status?.ready || !!statusError || pending
              }
              onClick={() => {
                if (!selected?.version) return;
                const { name, path, version } = selected;
                onConfirm({
                  title: "Create a public file link?",
                  message: `Anyone with this link can download “${name}” from the internet until the link expires or is revoked.`,
                  action: "Create public link",
                  requireConfirmation: true,
                  onConfirm: () =>
                    void mutate(async () => {
                      const share = await createShare(path, version, expiry);
                      setStatus((current) => ({
                        ready: true,
                        shares: [
                          ...(current?.shares ?? []).filter(
                            (item) => item.id !== share.id,
                          ),
                          share,
                        ],
                      }));
                      setSelected(null);
                      setFeedback(
                        "Public link created. Tailscale may need a few minutes to make it reachable.",
                      );
                    }),
                });
              }}
            >
              <Link2 size={16} /> {pending ? "Working…" : "Create public link"}
            </button>
          </div>
        </section>

        <section className="shares-panel" aria-labelledby="share-active">
          <h2 id="share-active">Active links</h2>
          {status?.shares.length === 0 && <p>No active links.</p>}
          <ul className="shares-list">
            {status?.shares.map((share) => (
              <li key={share.id} className="shares-item">
                <div>
                  <strong>{share.name}</strong>
                  <div className="shares-meta">
                    {fileSize(share.size)} · Expires{" "}
                    <time dateTime={share.expiresAt}>
                      {new Date(share.expiresAt).toLocaleString()}
                    </time>
                  </div>
                </div>
                <input
                  aria-label={`Public link for ${share.name}`}
                  readOnly
                  value={share.url}
                  onFocus={(event) => event.target.select()}
                />
                <div className="shares-link-actions">
                  <button
                    type="button"
                    disabled={!!statusError}
                    onClick={async () => {
                      setFeedback("");
                      try {
                        await navigator.clipboard.writeText(share.url);
                        setFeedback("Link copied.");
                      } catch {
                        setFeedback(
                          "Select the public link field to copy it manually.",
                        );
                      }
                    }}
                  >
                    <Copy size={16} /> Copy link
                  </button>
                  <button
                    type="button"
                    className="shares-danger"
                    disabled={pending}
                    onClick={() =>
                      onConfirm({
                        title: "Revoke public link?",
                        message: `Anyone using the link for “${share.name}” will lose access.`,
                        action: "Revoke link",
                        danger: true,
                        requireConfirmation: true,
                        onConfirm: () =>
                          void mutate(async () => {
                            await revokeShare(share.id);
                            setStatus(
                              (current) =>
                                current && {
                                  ...current,
                                  shares: current.shares.filter(
                                    (item) => item.id !== share.id,
                                  ),
                                },
                            );
                            setFeedback("Public link revoked.");
                          }),
                      })
                    }
                  >
                    <X size={16} /> Revoke
                  </button>
                </div>
              </li>
            ))}
          </ul>
        </section>
      </div>
    </div>
  );
}

function ShareFilePicker({
  onSelect,
}: {
  onSelect: (file: ServerFile) => void;
}) {
  const [path, setPath] = useState("/");
  const [input, setInput] = useState("/");
  const [offset, setOffset] = useState(0);
  const [refresh, setRefresh] = useState(0);
  const [listing, setListing] = useState<FileListing | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true);
    setError("");
    listFiles(
      { path, offset, q: "", hidden: false, sort: "name", order: "asc" },
      controller.signal,
    )
      .then((data) => {
        if (!controller.signal.aborted) {
          setListing(data);
          setInput(data.path);
        }
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) setError(errorText(error));
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [path, offset, refresh]);

  function open(next: string) {
    setPath(next);
    setInput(next);
    setOffset(0);
    setRefresh((value) => value + 1);
  }

  const entries = listing?.entries.filter(
    (file) =>
      file.kind === "directory" || (file.kind === "file" && file.version),
  );
  return (
    <div className="shares-picker" aria-busy={loading}>
      <form
        className="shares-location"
        onSubmit={(event) => {
          event.preventDefault();
          open(input);
        }}
      >
        <button
          type="button"
          aria-label="Parent directory"
          disabled={(listing?.path ?? path) === "/" || loading}
          onClick={() => {
            const current = listing?.path ?? path;
            open(current.slice(0, current.lastIndexOf("/")) || "/");
          }}
        >
          <ArrowUp size={16} />
        </button>
        <input
          aria-label="Server directory"
          value={input}
          onChange={(event) => setInput(event.target.value)}
        />
        <button type="submit">Go</button>
      </form>
      {loading ? (
        <p role="status">Loading files…</p>
      ) : error ? (
        <p className="shares-error" role="alert">
          {error}
        </p>
      ) : (
        <>
          <ul className="shares-file-list" aria-label="Choose a server file">
            {entries?.map((file) => (
              <li key={file.path}>
                <button
                  type="button"
                  onClick={() =>
                    file.kind === "directory" ? open(file.path) : onSelect(file)
                  }
                >
                  {file.kind === "directory" ? (
                    <Folder size={16} />
                  ) : (
                    <File size={16} />
                  )}
                  <span>{file.name}</span>
                  {file.kind === "file" && <small>{fileSize(file.size)}</small>}
                </button>
              </li>
            ))}
          </ul>
          {!entries?.length && (
            <p>No folders or eligible files on this page.</p>
          )}
          {listing && listing.total > listing.limit && (
            <div className="shares-pagination">
              <button
                type="button"
                disabled={offset === 0}
                onClick={() =>
                  setOffset(Math.max(0, listing.offset - listing.limit))
                }
              >
                Previous
              </button>
              <button
                type="button"
                disabled={listing.offset + listing.limit >= listing.total}
                onClick={() => setOffset(listing.offset + listing.limit)}
              >
                Next
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}
