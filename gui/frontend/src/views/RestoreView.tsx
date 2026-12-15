import { useEffect, useMemo, useState } from "react";
import {
  api,
  CachedIPSW,
  DeviceInfo,
  DownloadProgressPayload,
  Manifest,
  RestoreProgressPayload,
  RestoreResult
} from "../api";

interface Props {
  devices: DeviceInfo[];
  selectedECID: string;
  onSelectECID: (ecid: string) => void;
  cachedIPSWs: CachedIPSW[];
  onRefreshAll: () => Promise<void>;
}

export function RestoreView({
  devices,
  selectedECID,
  onSelectECID,
  cachedIPSWs,
  onRefreshAll
}: Props) {
  const [mode, setMode] = useState<"Erase" | "Update">("Erase");
  const [ipswPath, setIpswPath] = useState("");
  const [manifest, setManifest] = useState<Manifest | null>(null);
  const [inspectErr, setInspectErr] = useState("");
  const [verbose, setVerbose] = useState(false);
  const [force, setForce] = useState(false);

  const [confirmOpen, setConfirmOpen] = useState(false);
  const [confirmText, setConfirmText] = useState("");

  const [busy, setBusy] = useState(false);
  const [dlProgress, setDlProgress] = useState<DownloadProgressPayload | null>(null);
  const [progress, setProgress] = useState<RestoreProgressPayload | null>(null);
  const [logs, setLogs] = useState<string[]>([]);
  const [showLogs, setShowLogs] = useState(false);
  const [result, setResult] = useState<RestoreResult | null>(null);
  const [errorMsg, setErrorMsg] = useState("");
  const [infoMsg, setInfoMsg] = useState("");

  const device = useMemo(
    () => devices.find((d) => d.ecid_hex === selectedECID) || devices[0] || null,
    [devices, selectedECID]
  );

  useEffect(() => {
    if (!ipswPath && cachedIPSWs.length > 0) {
      const firstValid = cachedIPSWs.find((c) => !c.error && c.manifest);
      if (firstValid) {
        setIpswPath(firstValid.path);
        setManifest(firstValid.manifest || null);
      }
    }
  }, [cachedIPSWs, ipswPath]);

  useEffect(() => {
    const offRestore = api.onEvent<RestoreProgressPayload>("restore:progress", (p) => {
      setProgress(p);
      const line = `[${p.phase}] ${p.message}${p.overall_progress >= 0 ? ` (${p.overall_progress}%)` : ""}${p.device_state ? ` [${p.device_state}]` : ""}${p.error_text ? ` ERR=${p.error_text}` : ""}`;
      setLogs((prev) => [...prev.slice(-249), line]);
    });
    const offDL = api.onEvent<DownloadProgressPayload>("download:progress", (d) => {
      setDlProgress(d);
    });
    return () => {
      offRestore();
      offDL();
    };
  }, []);

  async function selectPath(path: string) {
    setIpswPath(path);
    setInspectErr("");
    setManifest(null);
    if (!path) return;
    const cached = cachedIPSWs.find((c) => c.path === path && c.manifest);
    if (cached?.manifest) {
      setManifest(cached.manifest);
      return;
    }
    try {
      const m = await api.inspectIPSW(path);
      setManifest(m);
    } catch (e) {
      setInspectErr(String(e));
    }
  }

  async function handleBrowse() {
    setErrorMsg("");
    try {
      const picked = await api.browseIPSW();
      if (picked) {
        await selectPath(picked);
      }
    } catch (e) {
      setErrorMsg(String(e));
    }
  }

  async function handleFetchLatest() {
    if (!device) return;
    setErrorMsg("");
    setInfoMsg("");
    setBusy(true);
    setDlProgress({ done: 0, total: 0, pct: 0 });
    try {
      const model = await api.lookupHardwareModel(device.chip_id, device.board_id);
      const signed = await api.lookupSignedIPSWs(model.identifier);
      if (!signed || signed.length === 0) {
        throw new Error(`No signed IPSWs found for ${model.identifier}`);
      }
      const latest = signed[0];
      setInfoMsg(`Downloading iOS ${latest.version} (${latest.buildid}) for ${model.name}...`);
      const downloaded = await api.downloadIPSW(latest);
      await onRefreshAll();
      await selectPath(downloaded);
      setInfoMsg(`Ready: iOS ${latest.version} (${latest.buildid}) verified by SHA-256.`);
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setDlProgress(null);
      setBusy(false);
    }
  }

  async function handleExitRecovery() {
    if (!device) return;
    setErrorMsg("");
    setInfoMsg("");
    setBusy(true);
    try {
      await api.exitRecovery(device.ecid_hex);
      setInfoMsg(`Sent auto-boot + reboot command to ${device.serial_number}.`);
      setTimeout(() => {
        void onRefreshAll();
      }, 2000);
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setBusy(false);
    }
  }

  async function executeRestore() {
    if (!device || !ipswPath) return;
    setConfirmOpen(false);
    setErrorMsg("");
    setInfoMsg("");
    setResult(null);
    setLogs([]);
    setShowLogs(true);
    setProgress({
      phase: "starting",
      message: "Preparing restore...",
      status: "Starting",
      operation: 0,
      progress: 0,
      overall_progress: 0,
      device_state: device.state_name
    });
    setBusy(true);
    try {
      const res = await api.startRestore({
        ecid_hex: device.ecid_hex,
        serial_number: device.serial_number,
        chip_id: device.chip_id,
        board_id: device.board_id,
        ipsw_path: ipswPath,
        mode,
        force,
        verbose,
        keep_extracted: false
      });
      setResult(res);
      await onRefreshAll();
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setBusy(false);
    }
  }

  const matchedIdentity = useMemo(() => {
    if (!device || !manifest) return null;
    return (
      manifest.identities.find(
        (id) =>
          id.chip_id === device.chip_id &&
          id.board_id === device.board_id &&
          id.restore_behavior === mode
      ) || null
    );
  }, [device, manifest, mode]);

  const confirmToken = mode === "Erase" ? "ERASE" : "UPDATE";
  const pct =
    progress && progress.overall_progress >= 0
      ? progress.overall_progress
      : progress && progress.progress >= 0
        ? progress.progress
        : 0;

  return (
    <>
      {errorMsg && (
        <div className="banner banner-err">
          <span>{errorMsg}</span>
          <button className="btn btn-sm btn-outlined" onClick={() => setErrorMsg("")}>
            Dismiss
          </button>
        </div>
      )}
      {infoMsg && (
        <div className="banner banner-ok">
          <span>{infoMsg}</span>
          <button className="btn btn-sm btn-outlined" onClick={() => setInfoMsg("")}>
            Dismiss
          </button>
        </div>
      )}

      <div className="card">
        <div className="card-header">
          <div>
            <h2 className="card-title">Connected Device</h2>
            <p className="card-subtitle">USB Recovery, DFU, or Booted device detected via AMDS</p>
          </div>
          {device && device.state === 2 && (
            <button
              className="btn btn-tonal btn-sm"
              disabled={busy}
              onClick={handleExitRecovery}
            >
              Exit Recovery Mode
            </button>
          )}
        </div>

        {devices.length === 0 ? (
          <div className="card-tonal">
            No connected iOS device found. Connect an iPhone or iPad via USB and click Refresh in the top bar.
          </div>
        ) : (
          <div className="field-group">
            {devices.length > 1 && (
              <select
                className="select"
                value={device?.ecid_hex || ""}
                onChange={(e) => onSelectECID(e.target.value)}
                disabled={busy}
              >
                {devices.map((d) => (
                  <option key={d.ecid_hex} value={d.ecid_hex}>
                    SN={d.serial_number} ({d.ecid_hex}) - {d.state_name}
                  </option>
                ))}
              </select>
            )}
            {device && (
              <div className="card-tonal row-between">
                <div className="row">
                  <span className="chip chip-primary mono">SN {device.serial_number}</span>
                  <span className="chip mono">ECID {device.ecid_hex}</span>
                  <span className="chip mono">
                    Chip {device.chip_id_hex} / Board {device.board_id_hex}
                  </span>
                </div>
                <span className={`chip ${device.state === 2 || device.state === 1 ? "chip-warn" : "chip-ok"}`}>
                  {device.state_name}
                </span>
              </div>
            )}
          </div>
        )}
      </div>

      <div className="card">
        <div className="card-header">
          <div>
            <h2 className="card-title">Firmware &amp; Restore Action</h2>
            <p className="card-subtitle">Choose restore mode and IPSW image</p>
          </div>
          <div className="segmented">
            <button
              type="button"
              className={`segmented-btn ${mode === "Erase" ? "active-danger" : ""}`}
              disabled={busy}
              onClick={() => setMode("Erase")}
            >
              Erase &amp; Restore
            </button>
            <button
              type="button"
              className={`segmented-btn ${mode === "Update" ? "active" : ""}`}
              disabled={busy}
              onClick={() => setMode("Update")}
            >
              Update (Keep Data)
            </button>
          </div>
        </div>

        <div className="field-group" style={{ gap: 12 }}>
          <div className="row">
            <select
              className="select"
              style={{ flex: 1, minWidth: 260 }}
              value={ipswPath}
              onChange={(e) => void selectPath(e.target.value)}
              disabled={busy}
            >
              <option value="">-- Select cached IPSW or browse file --</option>
              {cachedIPSWs.map((c) => (
                <option key={c.path} value={c.path}>
                  {c.manifest
                    ? `iOS ${c.manifest.product_version} (${c.manifest.product_build_version}) - ${c.path.split(/[\\/]/).pop()}`
                    : c.path}
                </option>
              ))}
              {ipswPath && !cachedIPSWs.some((c) => c.path === ipswPath) && (
                <option value={ipswPath}>{ipswPath}</option>
              )}
            </select>
            <button className="btn btn-outlined" disabled={busy} onClick={handleBrowse}>
              Browse .ipsw
            </button>
            <button
              className="btn btn-tonal"
              disabled={busy || !device}
              onClick={handleFetchLatest}
            >
              Fetch Latest Signed
            </button>
          </div>

          {dlProgress && (
            <div className="card-tonal field-group">
              <div className="row-between">
                <span>Downloading &amp; verifying latest signed IPSW...</span>
                <span className="mono">{dlProgress.pct}%</span>
              </div>
              <div className="progress-track">
                <div className="progress-fill" style={{ width: `${dlProgress.pct}%` }} />
              </div>
            </div>
          )}

          {inspectErr && <span className="chip chip-err">{inspectErr}</span>}

          {manifest && (
            <div className="row">
              <span className="chip">
                iOS {manifest.product_version} ({manifest.product_build_version})
              </span>
              <span className="chip">{manifest.supported_product_types.join(", ")}</span>
              {device &&
                (matchedIdentity ? (
                  <span className="chip chip-ok">
                    Hardware Match: {matchedIdentity.device_class} ({mode})
                  </span>
                ) : (
                  <span className="chip chip-err">
                    Hardware mismatch for {device.chip_id_hex}/{device.board_id_hex} ({mode})
                  </span>
                ))}
            </div>
          )}

          <div className="row-between" style={{ marginTop: 6 }}>
            <div className="row" style={{ gap: 18 }}>
              <label className="row" style={{ fontSize: 13, cursor: "pointer" }}>
                <input
                  type="checkbox"
                  checked={verbose}
                  onChange={(e) => setVerbose(e.target.checked)}
                  disabled={busy}
                />
                Verbose logs
              </label>
              <label className="row" style={{ fontSize: 13, cursor: "pointer" }}>
                <input
                  type="checkbox"
                  checked={force}
                  onChange={(e) => setForce(e.target.checked)}
                  disabled={busy}
                />
                Skip hardware check
              </label>
            </div>

            <button
              className={`btn ${mode === "Erase" ? "btn-danger" : "btn-filled"}`}
              disabled={busy || !device || !ipswPath || (!matchedIdentity && !force && !!manifest)}
              onClick={() => {
                setConfirmText("");
                setConfirmOpen(true);
              }}
            >
              {busy ? "Restore Running..." : mode === "Erase" ? "Erase & Restore Device" : "Update Device"}
            </button>
          </div>
        </div>
      </div>

      {(progress || result) && (
        <div className="card">
          <div className="card-header">
            <div>
              <h2 className="card-title">Restore Progress</h2>
              <p className="card-subtitle">
                {progress?.message || result?.message}
                {progress?.device_state ? ` • Device state: ${progress.device_state}` : ""}
              </p>
            </div>
            <div className="row">
              <button
                className="btn btn-sm btn-outlined"
                onClick={() => setShowLogs((s) => !s)}
              >
                {showLogs ? "Hide Log Stream" : "Show Log Stream"}
              </button>
              <button
                className="btn btn-sm btn-tonal"
                onClick={() => void api.openLogsDir()}
              >
                Open Logs Folder
              </button>
            </div>
          </div>

          <div className="field-group" style={{ gap: 10 }}>
            <div className="row-between">
              <span className="chip">{result ? (result.success ? "Complete" : "Failed") : progress?.status || "Working"}</span>
              <span className="mono">{pct}%</span>
            </div>
            <div className="progress-track">
              <div className="progress-fill" style={{ width: `${Math.max(0, Math.min(100, pct))}%` }} />
            </div>
            {(result?.log_path || progress?.log_path) && (
              <div className="mono" style={{ fontSize: 12, color: "var(--md-sys-color-on-surface-variant)" }}>
                Log file: {result?.log_path || progress?.log_path}
              </div>
            )}
            {showLogs && logs.length > 0 && <div className="log-box">{logs.join("\n")}</div>}
          </div>
        </div>
      )}

      {confirmOpen && device && (
        <div className="modal-backdrop">
          <div className="modal-card">
            <h2 className="card-title" style={{ fontSize: 20 }}>
              {mode === "Erase" ? "Confirm Full Device Wipe" : "Confirm iOS Update"}
            </h2>
            <p className="card-subtitle" style={{ fontSize: 14, lineHeight: 1.5 }}>
              {mode === "Erase"
                ? "This will permanently erase all data on the connected device and install the selected IPSW."
                : "This will flash the selected IPSW while preserving user data."}
            </p>
            <div className="card-tonal field-group mono" style={{ fontSize: 12 }}>
              <div>Serial: {device.serial_number}</div>
              <div>ECID:   {device.ecid_hex}</div>
              <div>Mode:   {mode}</div>
              <div>IPSW:   {ipswPath.split(/[\\/]/).pop()}</div>
            </div>
            <div className="field-group">
              <label className="field-label">Type {confirmToken} to continue</label>
              <input
                className="input mono"
                autoFocus
                value={confirmText}
                onChange={(e) => setConfirmText(e.target.value)}
                placeholder={confirmToken}
              />
            </div>
            <div className="row" style={{ justifyContent: "flex-end" }}>
              <button className="btn btn-outlined" onClick={() => setConfirmOpen(false)}>
                Cancel
              </button>
              <button
                className={`btn ${mode === "Erase" ? "btn-danger" : "btn-filled"}`}
                disabled={confirmText.trim() !== confirmToken}
                onClick={() => void executeRestore()}
              >
                Start {mode}
              </button>
            </div>
          </div>
        </div>
      )}
    </>
  );
}
