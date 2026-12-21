import { useEffect, useRef, useState, type FormEvent } from "react";
import { Check, Settings2, X } from "lucide-react";
import { Btn } from "./ui";
import {
  getVirtualMachineConfig,
  updateVirtualMachineConfig,
} from "../lib/api";
import type {
  UpdateVirtualMachineConfigInput,
  VirtualMachineConfig,
} from "../lib/types";
import "../styles/container-create.css";

function clampInt(value: string, fallback: number): number {
  const n = Number.parseInt(value, 10);
  return Number.isFinite(n) ? n : fallback;
}

export default function EditVirtualMachineDialog({
  name,
  onClose,
  onUpdated,
}: {
  name: string;
  onClose: () => void;
  onUpdated: (warnings: string[]) => Promise<void>;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const submitting = useRef(false);
  const [config, setConfig] = useState<VirtualMachineConfig | null>(null);
  const [loadError, setLoadError] = useState("");
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [done, setDone] = useState<string[] | null>(null);

  // Editable fields.
  const [vcpus, setVcpus] = useState(1);
  const [maxVcpus, setMaxVcpus] = useState(1);
  const [memoryMiB, setMemoryMiB] = useState(1024);
  const [maxMemoryMiB, setMaxMemoryMiB] = useState(1024);
  const [autostart, setAutostart] = useState(false);
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");

  useEffect(() => {
    dialog.current?.showModal();
  }, []);

  useEffect(() => {
    let active = true;
    void (async () => {
      try {
        const c = await getVirtualMachineConfig(name);
        if (!active) return;
        setConfig(c);
        setVcpus(c.vcpus);
        setMaxVcpus(c.maxVcpus);
        setMemoryMiB(c.memoryMiB);
        setMaxMemoryMiB(c.maxMemoryMiB);
        setAutostart(c.autostart);
        setTitle(c.title);
        setDescription(c.description);
      } catch (err) {
        if (active)
          setLoadError(
            err instanceof Error ? err.message : "Unable to load VM settings",
          );
      }
    })();
    return () => {
      active = false;
    };
  }, [name]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!config || submitting.current) return;
    submitting.current = true;
    setPending(true);
    setError("");

    // Send only the fields that changed.
    const input: UpdateVirtualMachineConfigInput = {};
    if (vcpus !== config.vcpus) input.vcpus = vcpus;
    if (maxVcpus !== config.maxVcpus) input.maxVcpus = maxVcpus;
    if (memoryMiB !== config.memoryMiB) input.memoryMiB = memoryMiB;
    if (maxMemoryMiB !== config.maxMemoryMiB) input.maxMemoryMiB = maxMemoryMiB;
    if (autostart !== config.autostart) input.autostart = autostart;
    if (title !== config.title) input.title = title;
    if (description !== config.description) input.description = description;

    if (Object.keys(input).length === 0) {
      submitting.current = false;
      setPending(false);
      onClose();
      return;
    }

    try {
      const result = await updateVirtualMachineConfig(name, input);
      setConfig(result.config);
      setDone(result.warnings);
      await onUpdated(result.warnings);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Unable to update VM");
    } finally {
      submitting.current = false;
      setPending(false);
    }
  }

  const hostCpus = config?.hostCpus || 1;
  const hostMemoryMiB = config?.hostMemoryMiB || 0;
  const running = config?.running ?? false;

  return (
    <dialog
      ref={dialog}
      className="container-create-dialog"
      aria-labelledby="vm-edit-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!submitting.current && !pending) onClose();
      }}
      onClick={(event) => {
        if (
          event.target === event.currentTarget &&
          !submitting.current &&
          !pending
        )
          onClose();
      }}
    >
      <div className="container-create-surface">
        <header>
          <div>
            <h2 id="vm-edit-title">
              <Settings2 size={20} /> Virtual machine settings
            </h2>
            <p>
              Edit <code>{name}</code> on qemu:///system. Changes are saved to
              the persistent definition.
            </p>
          </div>
          <button
            type="button"
            className="container-create-icon"
            aria-label="Close virtual machine settings"
            disabled={pending}
            onClick={onClose}
          >
            <X size={18} />
          </button>
        </header>

        {done ? (
          <div className="container-create-result" role="status">
            <Check size={28} />
            <h3>{name} updated</h3>
            {done.length ? (
              done.map((warning, i) => (
                <p key={i} className="container-create-warning">
                  {warning}
                </p>
              ))
            ) : (
              <p className="container-create-help">Settings applied.</p>
            )}
            <div className="container-create-actions">
              <Btn variant="primary" onClick={onClose}>
                Done
              </Btn>
            </div>
          </div>
        ) : !config && !loadError ? (
          <p className="container-create-help" style={{ marginTop: 20 }}>
            Loading virtual machine settings…
          </p>
        ) : loadError ? (
          <>
            <p className="container-create-error" role="alert">
              {loadError}
            </p>
            <footer>
              <button
                type="button"
                className="container-create-cancel"
                onClick={onClose}
              >
                Close
              </button>
            </footer>
          </>
        ) : (
          <form onSubmit={(event) => void submit(event)} aria-busy={pending}>
            <fieldset disabled={pending}>
              {running && (
                <p className="container-create-help">
                  This VM is running. CPU and memory <em>current</em> values
                  apply live when possible; maximums apply after the next
                  restart.
                </p>
              )}

              <p className="container-create-section-heading">Processor</p>
              <div className="container-create-grid vm-create-resources">
                <label>
                  vCPUs
                  <input
                    type="number"
                    min={1}
                    max={maxVcpus}
                    value={vcpus}
                    onChange={(e) => setVcpus(clampInt(e.target.value, vcpus))}
                  />
                </label>
                <label>
                  Maximum vCPUs
                  <input
                    type="number"
                    min={1}
                    max={hostCpus}
                    value={maxVcpus}
                    onChange={(e) =>
                      setMaxVcpus(clampInt(e.target.value, maxVcpus))
                    }
                  />
                </label>
              </div>
              <span className="container-create-help">
                Host has {hostCpus} logical CPUs.
              </span>

              <p className="container-create-section-heading">Memory</p>
              <div className="container-create-grid vm-create-resources">
                <label>
                  Memory (MiB)
                  <input
                    type="number"
                    min={256}
                    max={maxMemoryMiB}
                    step={256}
                    value={memoryMiB}
                    onChange={(e) =>
                      setMemoryMiB(clampInt(e.target.value, memoryMiB))
                    }
                  />
                </label>
                <label>
                  Maximum memory (MiB)
                  <input
                    type="number"
                    min={256}
                    max={hostMemoryMiB || undefined}
                    step={256}
                    value={maxMemoryMiB}
                    onChange={(e) =>
                      setMaxMemoryMiB(clampInt(e.target.value, maxMemoryMiB))
                    }
                  />
                </label>
              </div>
              <span className="container-create-help">
                {memoryMiB >= 1024
                  ? `${(memoryMiB / 1024).toFixed(1)} GiB`
                  : `${memoryMiB} MiB`}{" "}
                of {hostMemoryMiB ? `${hostMemoryMiB} MiB host total` : "host"}.
              </span>

              <p className="container-create-section-heading">General</p>
              <div className="container-create-grid">
                <label>
                  Title
                  <input
                    type="text"
                    maxLength={255}
                    value={title}
                    placeholder="(none)"
                    onChange={(e) => setTitle(e.target.value)}
                  />
                </label>
              </div>
              <label style={{ display: "block", marginTop: 10 }}>
                <span style={{ fontSize: 12 }}>Description</span>
                <textarea
                  value={description}
                  maxLength={4096}
                  rows={3}
                  placeholder="(none)"
                  onChange={(e) => setDescription(e.target.value)}
                  style={{ width: "100%", marginTop: 4, resize: "vertical" }}
                />
              </label>

              <label
                className="container-create-check"
                style={{ marginTop: 12 }}
              >
                <input
                  type="checkbox"
                  checked={autostart}
                  onChange={(e) => setAutostart(e.target.checked)}
                />
                Start automatically when the host boots
              </label>

              {error && (
                <p className="container-create-error" role="alert">
                  {error}
                </p>
              )}
            </fieldset>
            <footer>
              <button
                type="button"
                className="container-create-cancel"
                disabled={pending}
                onClick={onClose}
              >
                Cancel
              </button>
              <button
                type="submit"
                className="container-create-submit"
                disabled={pending}
              >
                {pending ? "Saving…" : "Save changes"}
              </button>
            </footer>
          </form>
        )}
      </div>
    </dialog>
  );
}
