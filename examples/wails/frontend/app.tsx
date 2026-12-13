import { useEffect, useState, useRef } from "react"
import { createRoot } from "react-dom/client"
import { Events } from "@wailsio/runtime"
import {
  Activity,
  ArrowUpRight,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  CircleAlert,
  Copy,
  Files,
  Folder,
  FolderOpen,
  HardDrive,
  LayoutDashboard,
  Layers3,
  PanelsTopLeft,
  Play,
  Plus,
  RefreshCw,
  Search,
  File,
  ChartNoAxesColumn,
  FolderPlus,
  FileVideo,
  FileImage,
} from "lucide-react"
import { disk, size, type Trace, type View, type Item } from "./disk"
import { Treemap } from "./treemap"
import "./style.css"

const sections = [
  ["Overview", LayoutDashboard],
  ["Files", Files],
  ["Categories", ChartNoAxesColumn],
  ["Largest files", ArrowUpRight],
  ["Possible copies", Copy],
] as const

function Inspector({ events, open, toggle }: { events: Trace[]; open: boolean; toggle: () => void }) {
  const last = events[0]
  return (
    <footer>
      <button className="inspector" onClick={toggle} aria-expanded={open}>
        <Activity size={17} /> <strong>soroi Inspector</strong>
        {(
          [
            ["reads", "Queries"],
            ["hits", "Cache hits"],
            ["merged", "Merged"],
            ["scans", "Disk scans"],
            ["retries", "Retries"],
          ] as const
        ).map(([key, label]) => (
          <span key={key}>
            {label} <b>{last?.[key] ?? 0}</b>
          </span>
        ))}
        {open ? <ChevronDown /> : <ChevronUp />}
      </button>
      {open && (
        <div className="trace">
          <div>
            <span>Time</span>
            <span>Event</span>
            <span>Query key</span>
            <span>Duration</span>
          </div>
          {events.map((e) => (
            <div key={e.seq}>
              <time>{e.time}</time>
              <b className={e.kind}>{e.kind.replaceAll("_", " ")}</b>
              <span>folder/{e.key}</span>
              <span>{e.ms ? e.ms.toFixed(2) + " ms" : "–"}</span>
            </div>
          ))}
        </div>
      )}
    </footer>
  )
}

function FileList({ rows, total }: { rows: Item[]; total: number }) {
  return rows.length === 0 ? (
    <p className="muted py-4">No matching files.</p>
  ) : (
    rows.map(({ Path, Bytes }) => {
      const Icon = /\.(mov|mp4)$/i.test(Path)
        ? FileVideo
        : /\.(png|psd|jpg)$/i.test(Path)
          ? FileImage
          : File
      return (
        <div className="file" key={Path} title={Path}>
          <Icon />
          <strong className="truncate">{Path.split(/[\\/]/).pop()}</strong>
          <span className="truncate">{Path.split(/[\\/]/).slice(0, -1).join("/") || "Root"}</span>
          <i>
            <i style={{ width: (total ? (Bytes / total) * 100 : 0) + "%" }} />
          </i>
          <strong>{size(Bytes)}</strong>
        </div>
      )
    })
  )
}

function App() {
  const [id, setId] = useState(Number(new URLSearchParams(location.search).get("folder")))
  const [folders, setFolders] = useState<string[]>([])
  const [expanded, setExpanded] = useState(false)
  const [tour, setTour] = useState("")
  const watches = useRef(Promise.resolve())
  const [page, setPage] = useState(0)
  const [state, setState] = useState<View>()
  const [events, setEvents] = useState<Trace[]>([])
  const [failure, setFailure] = useState(false)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState("")
  const [search, setSearch] = useState("")

  useEffect(() => {
    const stop = Events.On("trace", ({ data }) =>
      setEvents((previous) => [data, ...previous].sort((a, b) => b.seq - a.seq).slice(0, 60)),
    )
    const simulation = Events.On("simulation", ({ data }) => setFailure(data))
    disk
      .simulating()
      .then(setFailure)
      .catch((e) => setMessage(String(e)))
    disk
      .folders()
      .then(setFolders)
      .catch((e) => setMessage(String(e)))
    return () => {
      stop()
      simulation()
    }
  }, [])

  useEffect(() => {
    const token = crypto.getRandomValues(new Uint32Array(4)).join("-")
    let last = 0
    const stop = Events.On("report:" + token, ({ data }) => {
      const [snapshot, seq] = data as [View, number]
      if (seq <= last) return
      last = seq
      setState(snapshot)
    })
    // Keep fast folder switches in order even when native calls run concurrently.
    watches.current = watches.current.then(() => disk.watch(id, token)).catch((e) => setMessage(String(e)))
    return stop
  }, [id])

  function select(next: number) {
    if (next !== id) setState(undefined)
    setMessage("")
    setSearch("")
    setPage(0)
    setId(next)
  }

  async function act(action: () => Promise<void>) {
    setBusy(true)
    setMessage("")
    try {
      await action()
    } catch (e) {
      setMessage(String(e))
    } finally {
      setBusy(false)
    }
  }

  async function choose() {
    const index = await disk.choose()
    if (index < 0) return
    setFolders(await disk.folders())
    select(index)
  }

  async function play() {
    const pause = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))
    setExpanded(false)
    select(0)
    try {
      setTour("Five panels share one folder scan. Follow the counters below.")
      await pause(3000)
      select(1)
      setTour("A different folder gets its own query key.")
      await pause(2600)
      select(0)
      setTour("Back to Studio. Fresh results need no disk scan.")
      await pause(2900)
      await disk.generate(0)
      setTour("Added 100 MB. One rescan updates all five panels.")
      await pause(3100)
      await disk.simulate(true)
      setTour("Scan interrupted. The last report stays visible through three retries.")
      setExpanded(true)
      await pause(4700)
      await disk.simulate(false)
      setTour("Scans restored. All panels share the fresh report.")
      await pause(2700)
    } finally {
      setTour("")
    }
  }

  const data = state?.HasData ? state.Report : undefined
  const entries = data?.Largest ?? []
  const rows =
    page === 4
      ? (data?.Candidates ?? [])
      : page === 1
        ? entries
            .filter((i) => i.Path.toLowerCase().includes(search.toLowerCase()))
            .sort((a, b) => a.Path.localeCompare(b.Path))
        : page === 0
          ? entries.slice(0, 4)
          : entries
  const name = folders[id] ?? "Folder"
  const loading = state?.Fetching
  const status = !state || loading ? "Scanning" : state?.Error ? (data ? "Stale" : "Failed") : "Ready"

  return (
    <>
      <div className="workspace">
        <aside>
          <div className="brand">
            <Layers3 size={26} /> soroi
          </div>
          <div className="label">Browse</div>
          {sections.map(([title, Icon], i) => (
            <button
              key={title}
              className={page === i ? "selected" : ""}
              disabled={!!tour}
              onClick={() => setPage(i)}
            >
              <Icon />
              {title}
            </button>
          ))}
          <div className="label">Locations</div>
          <div className="locations">
            {folders.map((title, i) => (
              <button
                key={i}
                disabled={busy}
                className={id === i ? "active" : ""}
                onClick={() => select(i)}
              >
                {id === i ? <FolderOpen /> : <Folder />}
                <span className="truncate">{title}</span>
                {i < 2 && <small>DEMO</small>}
              </button>
            ))}
          </div>
          <button disabled={busy} onClick={() => act(choose)}>
            <FolderPlus />
            Select folder
          </button>
          <div className="demo mt-auto">
            <div className="label">Demo controls</div>
            <button className="play" disabled={busy || failure || !state} onClick={() => act(play)}>
              <Play />
              {tour ? "Playing demo…" : "Play demo"}
            </button>
            <button
              className="generate"
              disabled={busy || id !== 0 || loading}
              title="Create a 100 MB file in Studio only"
              onClick={() => act(async () => setMessage(await disk.generate(id)))}
            >
              <Plus />
              Add 100 MB
            </button>
            <button
              role="switch"
              aria-checked={failure}
              disabled={busy}
              onClick={() => act(() => disk.simulate(!failure))}
            >
              Fail scans <i className="switch" />
            </button>
          </div>
        </aside>
        <main>
          <header>
            <HardDrive />
            <span className="truncate">{name}</span>
            <ChevronRight />
            <strong>{sections[page][0]}</strong>
            <button className="ml-auto" disabled={busy} onClick={() => act(() => disk.open(id))}>
              <PanelsTopLeft />
              New window
            </button>
            <button disabled={busy || loading} onClick={() => act(() => disk.refresh(id))}>
              <RefreshCw className={loading ? "animate-spin" : ""} />
              Rescan
            </button>
          </header>
          <article>
            <div className="heading">
              <h1 className="truncate">{name}</h1>
              <span className={"badge " + status}>{status}</span>
            </div>
            {(tour || message || state?.Error || failure) && (
              <div className={tour && !failure ? "notice guide" : "notice"} role="status">
                {tour ? <Activity /> : <CircleAlert />}
                {tour || message || (failure ? "Simulated failure" : state?.Error)}
                {!tour && state?.Error && data && " · Showing the last successful scan."}
                {failure && !tour && (
                  <button onClick={() => act(() => disk.simulate(false))}>Restore scans</button>
                )}
              </div>
            )}
            <div className="metrics">
              <div>
                <small>Logical size</small>
                <b>{data ? size(data.Bytes) : "–"}</b>
              </div>
              <div>
                <small>Files</small>
                <b>{data?.Files.toLocaleString() ?? "–"}</b>
              </div>
              <div>
                <small>Folders</small>
                <b>{data?.Folders.toLocaleString() ?? "–"}</b>
              </div>
            </div>
            {data && (
              <>
                {(page === 0 || page === 2) && (
                  <section>
                    <h2>
                      Storage by type <small>{data.Categories?.length ?? 0} categories</small>
                    </h2>
                    <Treemap items={data.Categories ?? []} total={data.Bytes} />
                  </section>
                )}
                {page !== 2 && (
                  <section className="list">
                    <h2>
                      {page === 0 ? "Largest files" : sections[page][0]}
                      {page === 0 && (
                        <button disabled={!!tour} onClick={() => setPage(3)}>
                          View all <ChevronRight />
                        </button>
                      )}
                      {page === 1 && (
                        <label>
                          <Search />
                          <input
                            value={search}
                            placeholder="Filter files"
                            onChange={(e) => setSearch(e.target.value)}
                          />
                        </label>
                      )}
                    </h2>
                    {page === 4 && (
                      <p className="muted">
                        Same name and size. Contents have not been compared. Up to 100 matches.
                      </p>
                    )}
                    {(page === 1 || page === 3) && data.Files > 100 && (
                      <p className="muted">Showing the 100 largest files.</p>
                    )}
                    <FileList rows={rows} total={data.Bytes} />
                  </section>
                )}
              </>
            )}
          </article>
        </main>
      </div>
      <Inspector events={events} open={expanded} toggle={() => setExpanded(!expanded)} />
    </>
  )
}

createRoot(document.getElementById("root")!).render(<App />)
