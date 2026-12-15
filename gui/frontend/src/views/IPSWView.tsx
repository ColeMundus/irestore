import { useEffect, useState } from "react";
import {
  api,
  CachedIPSW,
  DeviceInfo,
  DownloadProgressPayload,
  FirmwareInfo,
  VerifyResult
} from "../api";

interface Props {
  devices: DeviceInfo[];
  cachedIPSWs: CachedIPSW[];
  onRefreshAll: () => Promise<void>;
}

export function IPSWView({ devices, cachedIPSWs, onRefreshAll }: Props) {
  const [modelID, setModelID] = useState("");
  const [detectedName, setDetectedName] = useState("");
  const [signedList, setSignedList] = useState<FirmwareInfo[]>([]);
  const [verifyMap, setVerifyMap] = useState<Record<string, VerifyResult>>({});
  const [dlProgress, setDlProgress] = useState<DownloadProgressPayload | null>(null);
  const [downloadingBuild, setDownloadingBuild] = useState("");
  const [busyVerify, setBusyVerify] = useState("");
  const [loadingSigned, setLoadingSigned] = useState(false);
  const [errorMsg, setErrorMsg] = useState("");
  const [infoMsg, setInfoMsg] = useState("");

  useEffect(() => {
    const off = api.onEvent<DownloadProgressPayload>("download:progress", (p) => {
      setDlProgress(p);
    });
    return off;
  }, []);

  useEffect(() => {
    if (!modelID && devices.length > 0) {
      const d = devices[0];
      void api
        .lookupHardwareModel(d.chip_id, d.board_id)
        .then((m) => {
          setModelID(m.identifier);
          setDetectedName(m.name);
        })
        .catch(() => {});
    }
  }, [devices, modelID]);

  async function handleLookupSigned() {
    if (!modelID.trim()) return;
    setErrorMsg("");
    setLoadingSigned(true);
    try {
      const fws = await api.lookupSignedIPSWs(modelID.trim());
      setSignedList(fws || []);
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setLoadingSigned(false);
    }
  }

  async function handleDownload(fw: FirmwareInfo) {
    setErrorMsg("");
    setInfoMsg("");
    setDownloadingBuild(fw.buildid);
    setDlProgress({ done: 0, total: fw.filesize, pct: 0 });
    try {
      const dest = await api.downloadIPSW(fw);
      setInfoMsg(`Downloaded and verified SHA-256: ${dest}`);
      await onRefreshAll();
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setDownloadingBuild("");
      setDlProgress(null);
    }
  }

  async function handleVerify(path: string) {
    setErrorMsg("");
    setBusyVerify(path);
    try {
      const res = await api.verifyIPSW(path);
      setVerifyMap((prev) => ({ ...prev, [path]: res }));
    } catch (e) {
      setErrorMsg(String(e));
    } finally {
      setBusyVerify("");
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
            <h2 className="card-title">Download Signed Firmware</h2>
            <p className="card-subtitle">
              Queries api.ipsw.me and downloads Apple CDN IPSWs with mandatory SHA-256 verification
              {detectedName ? ` • Detected ${detectedName}` : ""}
            </p>
          </div>
        </div>

        <div className="row" style={{ marginBottom: 14 }}>
          <input
            className="input mono"
            style={{ maxWidth: 260 }}
            value={modelID}
            onChange={(e) => setModelID(e.target.value)}
            placeholder="Model ID (e.g. iPhone17,3)"
          />
          <button
            className="btn btn-filled"
            disabled={!modelID.trim() || loadingSigned || !!downloadingBuild}
            onClick={() => void handleLookupSigned()}
          >
            {loadingSigned ? "Looking up..." : "Find Signed IPSWs"}
          </button>
        </div>

        {dlProgress && (
          <div className="card-tonal field-group" style={{ marginBottom: 14 }}>
            <div className="row-between">
              <span>
                Downloading build {downloadingBuild} (
                {Math.round(dlProgress.done / (1024 * 1024))} /{" "}
                {Math.round(dlProgress.total / (1024 * 1024))} MB)
              </span>
              <span className="mono">{dlProgress.pct}%</span>
            </div>
            <div className="progress-track">
              <div className="progress-fill" style={{ width: `${dlProgress.pct}%` }} />
            </div>
          </div>
        )}

        {signedList.length > 0 && (
          <table className="table">
            <thead>
              <tr>
                <th>Version</th>
                <th>Build</th>
                <th>Size</th>
                <th>SHA-256</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {signedList.map((fw) => (
                <tr key={fw.buildid}>
                  <td>iOS {fw.version}</td>
                  <td className="mono">{fw.buildid}</td>
                  <td>{Math.round(fw.filesize / (1024 * 1024))} MB</td>
                  <td className="mono" style={{ fontSize: 11 }}>
                    {fw.sha256sum.slice(0, 16)}...
                  </td>
                  <td style={{ textAlign: "right" }}>
                    <button
                      className="btn btn-sm btn-tonal"
                      disabled={!!downloadingBuild}
                      onClick={() => void handleDownload(fw)}
                    >
                      {downloadingBuild === fw.buildid ? "Downloading..." : "Download & Verify"}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      <div className="card">
        <div className="card-header">
          <div>
            <h2 className="card-title">Cached Local IPSWs</h2>
            <p className="card-subtitle">Apple iTunes / irestore firmware cache directories</p>
          </div>
          <button className="btn btn-sm btn-outlined" onClick={() => void onRefreshAll()}>
            Rescan Cache
          </button>
        </div>

        {cachedIPSWs.length === 0 ? (
          <div className="card-tonal">No cached IPSW files found.</div>
        ) : (
          <div className="field-group" style={{ gap: 10 }}>
            {cachedIPSWs.map((c) => {
              const vr = verifyMap[c.path];
              return (
                <div key={c.path} className="card-tonal field-group" style={{ gap: 8 }}>
                  <div className="row-between">
                    <div>
                      <div style={{ fontWeight: 600 }}>{c.path.split(/[\\/]/).pop()}</div>
                      <div className="mono" style={{ fontSize: 11, color: "var(--md-sys-color-on-surface-variant)" }}>
                        {c.path} • {Math.round(c.size_bytes / (1024 * 1024))} MB
                      </div>
                    </div>
                    <button
                      className="btn btn-sm btn-outlined"
                      disabled={busyVerify === c.path}
                      onClick={() => void handleVerify(c.path)}
                    >
                      {busyVerify === c.path ? "Hashing..." : "Verify SHA-256"}
                    </button>
                  </div>
                  {c.manifest && (
                    <div className="row">
                      <span className="chip">
                        iOS {c.manifest.product_version} ({c.manifest.product_build_version})
                      </span>
                      <span className="chip">{c.manifest.supported_product_types.join(", ")}</span>
                      {vr && (
                        <span
                          className={`chip ${
                            vr.signed === true ? "chip-ok" : vr.signed === false ? "chip-err" : "chip-warn"
                          }`}
                        >
                          {vr.match_note}
                        </span>
                      )}
                    </div>
                  )}
                  {vr && (
                    <div className="mono" style={{ fontSize: 11 }}>
                      SHA-256: {vr.sha256}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </>
  );
}
