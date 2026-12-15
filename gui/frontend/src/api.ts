export interface DeviceInfo {
  state: number;
  state_name: string;
  ecid: number;
  ecid_hex: string;
  chip_id: number;
  chip_id_hex: string;
  board_id: number;
  board_id_hex: string;
  product_id: number;
  product_type: number;
  location_id: number;
  serial_number: string;
  product_string?: string;
}

export interface BuildIdentity {
  chip_id: number;
  chip_id_hex: string;
  board_id: number;
  board_id_hex: string;
  device_class: string;
  variant: string;
  restore_behavior: string;
}

export interface Manifest {
  product_version: string;
  product_build_version: string;
  supported_product_types: string[];
  identities: BuildIdentity[];
}

export interface CachedIPSW {
  path: string;
  size_bytes: number;
  manifest?: Manifest;
  error?: string;
}

export interface DeviceModel {
  name: string;
  identifier: string;
  boardconfig: string;
  platform: string;
  cpid: number;
  bdid: number;
}

export interface FirmwareInfo {
  identifier: string;
  version: string;
  buildid: string;
  url: string;
  filesize: number;
  sha1sum: string;
  sha256sum: string;
  signed: boolean;
  releasedate: string;
}

export interface DoctorReport {
  backend_name: string;
  platform: string;
  supported: boolean;
  amds_dir?: string;
  amds_error?: string;
  driver_path?: string;
  driver_ok: boolean;
  amds_port_ok: boolean;
  amds_port_error?: string;
  devices: DeviceInfo[];
  devices_error?: string;
  cached_ipsws: CachedIPSW[];
}

export interface VerifyResult {
  path: string;
  version: string;
  build_id: string;
  sha256: string;
  signed?: boolean;
  match_note: string;
}

export interface StepResult {
  name: string;
  status: string;
  detail: string;
}

export interface SetupResult {
  dry_run: boolean;
  amds_needed: boolean;
  driver_needed: boolean;
  amds_url?: string;
  driver_url?: string;
  steps: StepResult[];
}

export interface RestoreParams {
  ecid_hex: string;
  serial_number: string;
  chip_id: number;
  board_id: number;
  ipsw_path: string;
  mode: "Erase" | "Update";
  force: boolean;
  verbose: boolean;
  keep_extracted: boolean;
}

export interface RestoreResult {
  success: boolean;
  log_path: string;
  message: string;
}

export interface RestoreProgressPayload {
  phase: string;
  message: string;
  status: string;
  operation: number;
  progress: number;
  overall_progress: number;
  device_state: string;
  error_text?: string;
  log_path?: string;
}

export interface DownloadProgressPayload {
  done: number;
  total: number;
  pct: number;
}

export interface SetupProgressPayload {
  step: string;
  detail: string;
  pct: number;
}

interface WailsAppBridge {
  GetVersion(): Promise<string>;
  GetDoctor(): Promise<DoctorReport>;
  ListDevices(): Promise<DeviceInfo[]>;
  ListCachedIPSWs(): Promise<CachedIPSW[]>;
  LookupHardwareModel(chipID: number, boardID: number): Promise<DeviceModel>;
  LookupSignedIPSWs(modelID: string): Promise<FirmwareInfo[]>;
  InspectIPSW(path: string): Promise<Manifest>;
  DownloadIPSW(fw: FirmwareInfo): Promise<string>;
  VerifyIPSW(path: string): Promise<VerifyResult>;
  BrowseIPSW(): Promise<string>;
  StartRestore(params: RestoreParams): Promise<RestoreResult>;
  ExitRecovery(ecidHex: string): Promise<void>;
  RunSetup(dryRun: boolean, amdsOnly: boolean, driverOnly: boolean): Promise<SetupResult>;
  OpenLogsDir(): Promise<void>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBridge;
      };
    };
    runtime?: {
      EventsOn(eventName: string, callback: (...data: any[]) => void): () => void;
    };
  }
}

function app(): WailsAppBridge {
  const bridge = window.go?.main?.App;
  if (!bridge) {
    throw new Error("Wails Go backend is unavailable outside desktop runtime");
  }
  return bridge;
}

export const api = {
  getVersion: () => app().GetVersion(),
  getDoctor: () => app().GetDoctor(),
  listDevices: () => app().ListDevices(),
  listCachedIPSWs: () => app().ListCachedIPSWs(),
  lookupHardwareModel: (chipID: number, boardID: number) => app().LookupHardwareModel(chipID, boardID),
  lookupSignedIPSWs: (modelID: string) => app().LookupSignedIPSWs(modelID),
  inspectIPSW: (path: string) => app().InspectIPSW(path),
  downloadIPSW: (fw: FirmwareInfo) => app().DownloadIPSW(fw),
  verifyIPSW: (path: string) => app().VerifyIPSW(path),
  browseIPSW: () => app().BrowseIPSW(),
  startRestore: (params: RestoreParams) => app().StartRestore(params),
  exitRecovery: (ecidHex: string) => app().ExitRecovery(ecidHex),
  runSetup: (dryRun: boolean, amdsOnly = false, driverOnly = false) => app().RunSetup(dryRun, amdsOnly, driverOnly),
  openLogsDir: () => app().OpenLogsDir(),
  onEvent: <T,>(eventName: string, handler: (payload: T) => void): (() => void) => {
    if (!window.runtime?.EventsOn) {
      return () => {};
    }
    return window.runtime.EventsOn(eventName, (payload: T) => handler(payload));
  }
};
