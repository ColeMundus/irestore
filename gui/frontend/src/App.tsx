import { useCallback, useEffect, useState } from "react";
import { api, CachedIPSW, DeviceInfo, DoctorReport } from "./api";
import { DoctorIcon, IpswIcon, RefreshIcon, RestoreIcon, ThemeIcon } from "./icons";
import { RestoreView } from "./views/RestoreView";
import { IPSWView } from "./views/IPSWView";
import { DoctorView } from "./views/DoctorView";

type Tab = "restore" | "ipsw" | "doctor";

export default function App() {
  const [tab, setTab] = useState<Tab>("restore");
  const [dark, setDark] = useState(false);
  const [version, setVersion] = useState("0.1.0");
  const [doctor, setDoctor] = useState<DoctorReport | null>(null);
  const [devices, setDevices] = useState<DeviceInfo[]>([]);
  const [selectedECID, setSelectedECID] = useState("");
  const [cachedIPSWs, setCachedIPSWs] = useState<CachedIPSW[]>([]);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", dark ? "dark" : "light");
  }, [dark]);

  const refreshAll = useCallback(async () => {
    setRefreshing(true);
    try {
      const [ver, doc, cached] = await Promise.all([
        api.getVersion().catch(() => "irestore"),
        api.getDoctor().catch(() => null),
        api.listCachedIPSWs().catch(() => [])
      ]);
      setVersion(ver);
      if (doc) {
        setDoctor(doc);
        const devs = doc.devices || [];
        setDevices(devs);
        setSelectedECID((prev) =>
          devs.length > 0 && !devs.some((d) => d.ecid_hex === prev) ? devs[0].ecid_hex : prev
        );
      } else {
        const devs = await api.listDevices().catch(() => []);
        setDevices(devs);
      }
      setCachedIPSWs(cached || []);
    } finally {
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void refreshAll();
  }, [refreshAll]);

  const activeDevice = devices.find((d) => d.ecid_hex === selectedECID) || devices[0];

  return (
    <div className="app-shell">
      <aside className="nav-rail">
        <div className="nav-brand">
          <div className="nav-logo">iR</div>
          <span className="nav-title">irestore</span>
        </div>

        <nav className="nav-items">
          <button
            className={`nav-item ${tab === "restore" ? "active" : ""}`}
            onClick={() => setTab("restore")}
          >
            <div className="nav-pill">
              <RestoreIcon />
            </div>
            <span className="nav-label">Restore</span>
          </button>

          <button
            className={`nav-item ${tab === "ipsw" ? "active" : ""}`}
            onClick={() => setTab("ipsw")}
          >
            <div className="nav-pill">
              <IpswIcon />
            </div>
            <span className="nav-label">IPSWs</span>
          </button>

          <button
            className={`nav-item ${tab === "doctor" ? "active" : ""}`}
            onClick={() => setTab("doctor")}
          >
            <div className="nav-pill">
              <DoctorIcon />
            </div>
            <span className="nav-label">Doctor</span>
          </button>
        </nav>

        <div className="nav-footer">
          <button
            className="icon-btn"
            title={dark ? "Switch to light mode" : "Switch to dark mode"}
            onClick={() => setDark((d) => !d)}
          >
            <ThemeIcon dark={dark} />
          </button>
          <span className="version-pill">v{version.replace(/^irestore\s+/, "").split(" ")[0]}</span>
        </div>
      </aside>

      <div className="workspace">
        <header className="top-bar">
          <div className="top-bar-title">
            <h1>
              {tab === "restore"
                ? "Restore & Recovery"
                : tab === "ipsw"
                  ? "IPSW Firmware Manager"
                  : "Doctor & Setup"}
            </h1>
            <p>
              {tab === "restore"
                ? "Direct MobileDevice.dll recovery, update, and clean wipe utility"
                : tab === "ipsw"
                  ? "Fetch signed Apple firmware and verify SHA-256 checksums"
                  : "Verify and install Apple Mobile Device Support and USB drivers"}
            </p>
          </div>

          <div className="top-bar-actions">
            {activeDevice ? (
              <span className="chip chip-primary mono">
                {activeDevice.serial_number} • {activeDevice.state_name}
              </span>
            ) : (
              <span className="chip">No Device Connected</span>
            )}
            <button
              className="btn btn-tonal btn-sm"
              disabled={refreshing}
              onClick={() => void refreshAll()}
            >
              <RefreshIcon />
              {refreshing ? "Scanning..." : "Refresh"}
            </button>
          </div>
        </header>

        <main className="main-scroll">
          {tab === "restore" && (
            <RestoreView
              devices={devices}
              selectedECID={selectedECID}
              onSelectECID={setSelectedECID}
              cachedIPSWs={cachedIPSWs}
              onRefreshAll={refreshAll}
            />
          )}
          {tab === "ipsw" && (
            <IPSWView
              devices={devices}
              cachedIPSWs={cachedIPSWs}
              onRefreshAll={refreshAll}
            />
          )}
          {tab === "doctor" && (
            <DoctorView doctor={doctor} onRefreshAll={refreshAll} />
          )}
        </main>
      </div>
    </div>
  );
}
