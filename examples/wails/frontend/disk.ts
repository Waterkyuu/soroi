import { Call } from "@wailsio/runtime"

export type Item = { Path: string; Bytes: number }
export type Report = {
  Bytes: number
  Files: number
  Folders: number
  Categories: Item[] | null
  Largest: Item[] | null
  Candidates: Item[] | null
}
export type View = {
  Report: Report
  HasData: boolean
  Fetching: boolean
  Stale: boolean
  Error: string
}
export type Trace = {
  seq: number
  time: string
  kind: string
  key: string
  ms: number
  reads: number
  hits: number
  merged: number
  retries: number
  scans: number
}

export const disk = {
  folders: (): Promise<string[]> => Call.ByName("main.Disk.Folders"),
  choose: (): Promise<number> => Call.ByName("main.Disk.Choose"),
  watch: (id: number, token: string): Promise<void> => Call.ByName("main.Disk.Watch", id, token),
  refresh: (id: number): Promise<void> => Call.ByName("main.Disk.Refresh", id),
  generate: (id: number): Promise<string> => Call.ByName("main.Disk.Generate", id),
  open: (id: number): Promise<void> => Call.ByName("main.Disk.NewWindow", id),
  simulate: (on: boolean): Promise<void> => Call.ByName("main.Disk.Simulate", on),
  simulating: (): Promise<boolean> => Call.ByName("main.Disk.Simulating"),
}

export function size(bytes: number) {
  const scale = Math.min(4, Math.floor(Math.log10(Math.max(1, bytes)) / 3))
  const n = bytes / 1000 ** scale
  return (
    n.toLocaleString("en-US", { maximumFractionDigits: 2 }) + " " + ["B", "KB", "MB", "GB", "TB"][scale]
  )
}
