import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Check, MonitorCog, X } from "lucide-react";
import { Btn } from "./ui";
import {
  createVirtualMachine,
  getVirtualMachineCreateOptions,
} from "../lib/api";
import type {
  CreateVirtualMachineResult,
  VirtualMachineCreateOptions,
  VirtualMachineOS,
} from "../lib/types";
import "../styles/container-create.css";

type SizeKey = "small" | "medium" | "large" | "custom";

const SIZES: Record<
  Exclude<SizeKey, "custom">,
  { label: string; vcpus: number; memoryMiB: number; diskGiB: number }
> = {
  small: { label: "Small", vcpus: 1, memoryMiB: 2048, diskGiB: 20 },
  medium: { label: "Medium", vcpus: 2, memoryMiB: 4096, diskGiB: 40 },
  large: { label: "Large", vcpus: 4, memoryMiB: 8192, diskGiB: 80 },
};

function guessOS(imageName: string): VirtualMachineOS {
  const name = imageName.toLowerCase();
  if (/(^|[^a-z])win/.test(name)) return "windows";
  if (
    /(ubuntu|debian|fedora|centos|rocky|alma|arch|suse|mint|xubuntu|kali|alpine|linux)/.test(
      name,
    )
  )
    return "linux";
  return "other";
}

function formatGiB(bytes: number) {
  return `${Math.floor(bytes / 2 ** 30)} GiB`;
}

export default function CreateVirtualMachineDialog({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: (result: CreateVirtualMachineResult) => Promise<void>;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const submitting = useRef(false);
  const [options, setOptions] = useState<VirtualMachineCreateOptions | null>(
    null,
  );
  const [loadError, setLoadError] = useState("");
  const [name, setName] = useState("");
  const [os, setOS] = useState<VirtualMachineOS>("linux");
  const [image, setImage] = useState("");
  const [source, setSource] = useState<"iso" | "disk">("iso");
  const [disk, setDisk] = useState("");
  const [firmware, setFirmware] = useState<"uefi" | "bios">("uefi");
  const [size, setSize] = useState<SizeKey>("medium");
  const [vcpus, setVcpus] = useState("2");
  const [memoryGiB, setMemoryGiB] = useState("4");
  const [diskGiB, setDiskGiB] = useState("40");
  const [network, setNetwork] = useState("");
  const [start, setStart] = useState(true);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<CreateVirtualMachineResult | null>(null);

  useEffect(() => {
    const element = dialog.current;
    element?.showModal();
    return () => element?.close();
  }, []);

  useEffect(() => {
    let active = true;
    getVirtualMachineCreateOptions()
      .then((value) => {
        if (!active) return;
        setOptions(value);
        setNetwork(value.networks[0] || "");
      })
      .catch((cause) => {
        if (active)
          setLoadError(
            cause instanceof Error
              ? cause.message
              : "Unable to load virtual machine options",
          );
      });
    return () => {
      active = false;
    };
  }, []);

  const hostCpus = Math.max(1, options?.hostCpus || 1);
  const hostMemoryMiB = options?.hostMemoryMiB || 0;
  const resources = useMemo(() => {
    if (size === "custom")
      return {
        vcpus: Number(vcpus),
        memoryMiB: Math.round(Number(memoryGiB) * 1024),
        diskGiB: Number(diskGiB),
      };
    const preset = SIZES[size];
    return {
      vcpus: Math.min(preset.vcpus, hostCpus),
      memoryMiB: hostMemoryMiB
        ? Math.min(preset.memoryMiB, hostMemoryMiB)
        : preset.memoryMiB,
      diskGiB: os === "windows" ? Math.max(preset.diskGiB, 64) : preset.diskGiB,
    };
  }, [size, vcpus, memoryGiB, diskGiB, hostCpus, hostMemoryMiB, os]);

  const importing = source === "disk";
  const selectedDisk = options?.disks?.find((item) => item.path === disk);
  const chooseSource = (value: "iso" | "disk") => {
    setSource(value);
    // Prebuilt images (Kali, cloud images) usually boot with legacy BIOS.
    setFirmware(value === "disk" ? "bios" : "uefi");
  };
  const chooseDisk = (path: string) => {
    setDisk(path);
    const selected = options?.disks?.find((item) => item.path === path);
    if (selected) setOS(guessOS(selected.name));
  };
  const chooseImage = (path: string) => {
    setImage(path);
    const selected = options?.images.find((item) => item.path === path);
    if (selected) setOS(guessOS(selected.name));
  };

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (submitting.current || result || !options?.available) return;
    submitting.current = true;
    setPending(true);
    setError("");
    try {
      const created = await createVirtualMachine({
        name: name.trim(),
        os,
        vcpus: resources.vcpus,
        memoryMiB: resources.memoryMiB,
        diskGiB: importing ? 0 : resources.diskGiB,
        installImage: importing ? "" : image,
        sourceDisk: importing ? disk : "",
        firmware,
        network,
        start,
      });
      setResult(created);
      await onCreated(created);
    } catch (cause) {
      setError(
        cause instanceof Error
          ? cause.message
          : "Unable to create the virtual machine. Refresh the list before retrying.",
      );
    } finally {
      submitting.current = false;
      setPending(false);
    }
  };

  const unavailable = options && !options.available;

  return (
    <dialog
      ref={dialog}
      className="container-create-dialog"
      aria-labelledby="vm-create-title"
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
            <h2 id="vm-create-title">
              <MonitorCog size={20} /> Create virtual machine
            </h2>
            <p>
              New QEMU/KVM guest on qemu:///system, installed from an ISO or
              from an existing disk image.
            </p>
          </div>
          <button
            type="button"
            className="container-create-icon"
            aria-label="Close create virtual machine"
            disabled={pending}
            onClick={onClose}
          >
            <X size={18} />
          </button>
        </header>

        {result ? (
          <div className="container-create-result" role="status">
            <Check size={28} />
            <h3>{result.name} created</h3>
            <code>{result.diskPath}</code>
            <p>
              {result.started
                ? "libvirt started the virtual machine."
                : result.startError ||
                  "The virtual machine was created without starting it."}
            </p>
            {result.display && (
              <p className="container-create-help">
                Console: <code>{result.display}</code> (listens on the server
                loopback). Open it with virt-manager over SSH, or tunnel it with{" "}
                <code>ssh -L 5900:127.0.0.1:5900 server</code>.
              </p>
            )}
            {result.warnings.map((warning, i) => (
              <p key={i} className="container-create-warning">
                {warning}
              </p>
            ))}
            <div className="container-create-actions">
              <Btn variant="primary" onClick={onClose}>
                Done
              </Btn>
            </div>
          </div>
        ) : !options && !loadError ? (
          <p className="container-create-help" style={{ marginTop: 20 }}>
            Loading libvirt options…
          </p>
        ) : loadError || unavailable ? (
          <>
            <p className="container-create-error" role="alert">
              {loadError || options?.reason}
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
              <div className="vm-create-field">
                <span>Source</span>
                <div
                  className="container-create-modes"
                  role="radiogroup"
                  aria-label="Source"
                >
                  {(
                    [
                      ["iso", "Install from ISO"],
                      ["disk", "Import existing disk"],
                    ] as const
                  ).map(([value, label]) => (
                    <button
                      type="button"
                      role="radio"
                      key={value}
                      aria-checked={source === value}
                      onClick={() => chooseSource(value)}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </div>
              <div className="container-create-grid">
                <label>
                  Name
                  <input
                    autoFocus
                    required
                    maxLength={63}
                    pattern="[A-Za-z0-9][A-Za-z0-9_.\-]*"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    placeholder="ubuntu-lab"
                    autoComplete="off"
                  />
                </label>
                {importing ? (
                  <label>
                    Disk image
                    <select
                      required
                      value={disk}
                      onChange={(event) => chooseDisk(event.target.value)}
                    >
                      <option value="">Choose a disk…</option>
                      {options?.disks?.map((item) => (
                        <option key={item.path} value={item.path}>
                          {item.name} · {item.pool} ·{" "}
                          {formatGiB(item.capacityBytes)}
                        </option>
                      ))}
                    </select>
                  </label>
                ) : (
                  <label>
                    Installation media
                    <select
                      value={image}
                      onChange={(event) => chooseImage(event.target.value)}
                    >
                      <option value="">None (empty disk)</option>
                      {options?.images.map((item) => (
                        <option key={item.path} value={item.path}>
                          {item.name} · {item.pool}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              </div>
              {importing && (
                <p className="container-create-help">
                  {options?.disks?.length
                    ? "The image is used in place, not copied. QEMU must be able to read its folder. Supported formats: qcow2 and raw (.qcow2, .img, .raw) not attached to another VM."
                    : "No unused qcow2 or raw disk images found. Put the image in a libvirt storage pool directory, such as /var/lib/libvirt/images, and reopen this dialog."}
                </p>
              )}
              {!importing && options?.images.length === 0 && (
                <p className="container-create-help">
                  No ISO images found. Copy an .iso into a libvirt storage pool
                  directory, such as /var/lib/libvirt/images, and reopen this
                  dialog.
                </p>
              )}
              <div className="vm-create-field">
                <span>Operating system</span>
                <div
                  className="container-create-modes"
                  role="radiogroup"
                  aria-label="Operating system"
                >
                  {(
                    [
                      ["linux", "Linux"],
                      ["windows", "Windows"],
                      ["other", "Other"],
                    ] as const
                  ).map(([value, label]) => (
                    <button
                      type="button"
                      role="radio"
                      key={value}
                      aria-checked={os === value}
                      onClick={() => setOS(value)}
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </div>
              <div className="vm-create-field">
                <span>Size</span>
                <div
                  className="container-create-modes"
                  role="radiogroup"
                  aria-label="Size"
                >
                  {(["small", "medium", "large", "custom"] as const).map(
                    (value) => (
                      <button
                        type="button"
                        role="radio"
                        key={value}
                        aria-checked={size === value}
                        onClick={() => {
                          if (value === "custom" && size !== "custom") {
                            setVcpus(String(resources.vcpus));
                            setMemoryGiB(String(resources.memoryMiB / 1024));
                            setDiskGiB(String(resources.diskGiB));
                          }
                          setSize(value);
                        }}
                      >
                        {value === "custom" ? "Custom" : SIZES[value].label}
                      </button>
                    ),
                  )}
                </div>
                <span className="container-create-help">
                  {resources.vcpus} vCPU ·{" "}
                  {(resources.memoryMiB / 1024).toLocaleString()} GiB RAM ·{" "}
                  {importing ? (
                    selectedDisk ? (
                      `${selectedDisk.format} disk ${selectedDisk.name} (${formatGiB(selectedDisk.capacityBytes)})`
                    ) : (
                      "existing disk"
                    )
                  ) : (
                    <>
                      {resources.diskGiB} GiB disk in pool “{options?.pool}” (
                      {formatGiB(options?.poolAvailableBytes || 0)} free, grows
                      on demand)
                    </>
                  )}
                </span>
              </div>
              {size === "custom" && (
                <div
                  className="container-create-grid vm-create-resources"
                  style={{ gridTemplateColumns: "repeat(3, minmax(0, 1fr))" }}
                >
                  <label>
                    vCPUs
                    <input
                      required
                      type="number"
                      min={1}
                      max={hostCpus}
                      value={vcpus}
                      onChange={(event) => setVcpus(event.target.value)}
                    />
                  </label>
                  <label>
                    Memory (GiB)
                    <input
                      required
                      type="number"
                      min={0.25}
                      step={0.25}
                      max={hostMemoryMiB ? hostMemoryMiB / 1024 : undefined}
                      value={memoryGiB}
                      onChange={(event) => setMemoryGiB(event.target.value)}
                    />
                  </label>
                  {!importing && (
                    <label>
                      Disk (GiB)
                      <input
                        required
                        type="number"
                        min={1}
                        max={4096}
                        value={diskGiB}
                        onChange={(event) => setDiskGiB(event.target.value)}
                      />
                    </label>
                  )}
                </div>
              )}
              {importing && (
                <div className="vm-create-field">
                  <span>Boot firmware</span>
                  <div
                    className="container-create-modes"
                    role="radiogroup"
                    aria-label="Boot firmware"
                  >
                    {(
                      [
                        ["bios", "BIOS (legacy)"],
                        ["uefi", "UEFI"],
                      ] as const
                    ).map(([value, label]) => (
                      <button
                        type="button"
                        role="radio"
                        key={value}
                        aria-checked={firmware === value}
                        onClick={() => setFirmware(value)}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                  <span className="container-create-help">
                    Must match how the image was installed. Prebuilt images such
                    as Kali QEMU use BIOS; recent Windows installs use UEFI.
                  </span>
                </div>
              )}
              {os === "windows" && (
                <p className="container-create-help">
                  Windows guests use SATA disk and e1000e network so the
                  installer works without extra drivers
                  {firmware === "uefi" ? ", plus Secure Boot" : ""}
                  {options?.tpmAvailable ? " and an emulated TPM 2.0." : "."}
                </p>
              )}
              {(options?.networks.length || 0) > 1 && (
                <label>
                  Network
                  <select
                    value={network}
                    onChange={(event) => setNetwork(event.target.value)}
                  >
                    {options?.networks.map((item) => (
                      <option key={item} value={item}>
                        {item}
                      </option>
                    ))}
                  </select>
                </label>
              )}
              <label className="container-create-check">
                <input
                  type="checkbox"
                  checked={start}
                  onChange={(event) => setStart(event.target.checked)}
                />{" "}
                Start after creation
              </label>
            </fieldset>
            {error && (
              <p className="container-create-error" role="alert">
                {error}
              </p>
            )}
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
                {pending
                  ? "Creating…"
                  : start
                    ? "Create and start"
                    : "Create virtual machine"}
              </button>
            </footer>
          </form>
        )}
      </div>
    </dialog>
  );
}
