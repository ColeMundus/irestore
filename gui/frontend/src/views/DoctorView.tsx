import { useEffect, useState } from "react";
import {
  api,
  DoctorReport,
  SetupProgressPayload,
  SetupResult
} from "../api";

interface Props {
  doctor: DoctorReport | null;
  onRefreshAll: () => Promise<void>;
}

export function DoctorView({ doctor, onRefreshAll }: Props) {
  const [busy, setBusy] = useState(false);
  const [setupRes, setSetupRes] = useState<SetupResult | null>(null);
  const [progress, setProgress] = useState<SetupProgressPayload | null>(null);
  const [errorMsg, setErrorMsg] = useState("");

  useEffect(() => {
    const off = api.onEvent<SetupProgressPayload>("setup:progress", (p) => {
      setProgress(p);
    });
    return off;
  }, []);

  async function handleSetup(dryRun: boolean) {
    setErrorMsg("");
    setBusy(true);
    setProgress(null);
    try {
      const res = await api.runSetup(dryRun);
      setSetupRes(res);
      if (!dryRun) {
        await onRefreshAll();
      }
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setBusy(false);
    }
  }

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

      <div className="card">
        <div className="card-header">
          <div>
            <h2 className="card-title">System Diagnostics</h2>
            <p className="card-subtitle">
              Backend: {doctor?.backend_name || "..."} ({doctor?.platform || "..."})
            </p>
          </div>
          <button className="btn btn-sm btn-outlined" onClick={() => void onRefreshAll()}>
            Re-check
          </button>
        </div>

        <div className="grid-2">
          <div className="card-tonal field-group">
            <div className="row-between">
              <strong>MobileDevice.dll (AMDS)</strong>
              <span className={`chip ${doctor && !doctor.amds_error ? "chip-ok" : "chip-err"}`}>
                {doctor && !doctor.amds_error ? "Ready" : "Missing"}
              </span>
            </div>
            <div className="mono" style={{ fontSize: 12 }}>
              {doctor?.amds_dir || doctor?.amds_error || "Checking..."}
            </div>
          </div>

          <div className="card-tonal field-group">
            <div className="row-between">
              <strong>Apple USB Driver</strong>
              <span className={`chip ${doctor?.driver_ok ? "chip-ok" : "chip-err"}`}>
                {doctor?.driver_ok ? "Installed" : "Missing"}
              </span>
            </div>
            <div className="mono" style={{ fontSize: 12 }}>
              {doctor?.driver_path || "Checking..."}
            </div>
          </div>

          <div className="card-tonal field-group">
            <div className="row-between">
              <strong>AMDS usbmuxd (127.0.0.1:27015)</strong>
              <span className={`chip ${doctor?.amds_port_ok ? "chip-ok" : "chip-warn"}`}>
                {doctor?.amds_port_ok ? "Listening" : "Not Listening"}
              </span>
            </div>
            <div className="mono" style={{ fontSize: 12 }}>
              {doctor?.amds_port_ok
                ? "TCP 27015 reachable (required during RestoreOS phase)"
                : doctor?.amds_port_error || "Not running"}
            </div>
          </div>

          <div className="card-tonal field-group">
            <div className="row-between">
              <strong>Connected Devices</strong>
              <span className="chip chip-primary">{doctor?.devices?.length || 0}</span>
            </div>
            <div className="mono" style={{ fontSize: 12 }}>
              {doctor?.devices?.length
                ? doctor.devices.map((d) => `${d.serial_number} (${d.state_name})`).join(", ")
                : doctor?.devices_error || "None currently attached"}
            </div>
          </div>
        </div>
      </div>

      <div className="card">
        <div className="card-header">
          <div>
            <h2 className="card-title">Official Prerequisite Installer</h2>
            <p className="card-subtitle">
              Downloads Apple's official iTunes64Setup.exe, verifies its Apple Inc. Authenticode signature, extracts and installs ONLY AppleMobileDeviceSupport64.msi (never installs iTunes), and installs Microsoft Update Catalog's signed Apple USB driver if needed.
            </p>
          </div>
        </div>

        <div className="row" style={{ marginBottom: 14 }}>
          <button
            className="btn btn-outlined"
            disabled={busy}
            onClick={() => void handleSetup(true)}
          >
            Preview Setup Plan (Dry-Run)
          </button>
          <button
            className="btn btn-filled"
            disabled={busy}
            onClick={() => void handleSetup(false)}
          >
            {busy ? "Running Setup..." : "Install Missing Prerequisites"}
          </button>
        </div>

        {progress && (
          <div className="card-tonal field-group" style={{ marginBottom: 14 }}>
            <div className="row-between">
              <span>{progress.detail}</span>
              <span className="mono">{progress.pct}%</span>
            </div>
            <div className="progress-track">
              <div className="progress-fill" style={{ width: `${progress.pct}%` }} />
            </div>
          </div>
        )}

        {setupRes && (
          <table className="table">
            <thead>
              <tr>
                <th>Component</th>
                <th>Status</th>
                <th>Detail</th>
              </tr>
            </thead>
            <tbody>
              {setupRes.steps.map((s) => (
                <tr key={s.name}>
                  <td>{s.name}</td>
                  <td>
                    <span
                      className={`chip ${
                        s.status === "installed" || s.status === "present"
                          ? "chip-ok"
                          : s.status === "failed"
                            ? "chip-err"
                            : "chip-primary"
                      }`}
                    >
                      {s.status}
                    </span>
                  </td>
                  <td className="mono" style={{ fontSize: 12 }}>
                    {s.detail}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </>
  );
}
