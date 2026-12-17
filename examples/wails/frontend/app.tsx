import { useEffect, useState } from "react"
import { createRoot } from "react-dom/client"
import { Call, Events } from "@wailsio/runtime"
import {
  Activity,
  Check,
  CircleCheck,
  FileCode2,
  FolderOpen,
  GitBranch,
  GitCommitHorizontal,
  GitFork,
  History,
  Minus,
  Plus,
  RefreshCw,
  Rows3,
  X,
} from "lucide-react"
import "./style.css"

type Change = { Path: string; Index: string; Work: string }
type Revision = { ID: string; Subject: string; Author: string }
type Snapshot = {
  Status: { Branch: string; Head: string; Files: Change[] | null }
  Patch: string
  Log: Revision[] | null
  Version: string
  Busy: boolean
  Error: string
}
type Receipt = { Refreshed: string[]; Warning: string }
type Action = "stage" | "unstage" | "commit"
const historyWindow = new URLSearchParams(location.search).has("history")

function Patch({ text }: { text: string }) {
  if (!text)
    return (
      <div className="empty">
        <Rows3 />
        Stage a file to review its changes.
      </div>
    )
  // Only strip file headers before the first hunk. Source lines can also start with +++ or ---.
  let inHunk = false
  const lines = text
    .trimEnd()
    .split("\n")
    .filter((line) => {
      if (line.startsWith("diff --git ")) inHunk = false
      if (line.startsWith("@@")) inHunk = true
      return inHunk || !/^(index |--- |\+\+\+ )/.test(line)
    })
  const additions = lines.filter((line) => line.startsWith("+")).length
  const deletions = lines.filter((line) => line.startsWith("-")).length
  return (
    <div className="diff">
      <div className="diffbar">
        <Rows3 size={16} /> Staged diff <span className="grow" />
        <span className="added">+{additions}</span>
        <span className="removed">−{deletions}</span>
      </div>
      <pre tabIndex={0}>
        {lines.map((line, i) => {
          if (line.startsWith("diff --git "))
            return <b key={i}>{line.slice(11).replace(/^a\//, "").split(" b/")[0]}</b>
          const style = line.startsWith("+")
            ? "plus"
            : line.startsWith("-")
              ? "minus"
              : line.startsWith("@@")
                ? "hunk"
                : ""
          return (
            <span key={i} className={style}>
              {line + "\n"}
            </span>
          )
        })}
      </pre>
    </div>
  )
}

function Timeline({ rows, staged, working }: { rows: Revision[]; staged: number; working: number }) {
  return (
    <>
      <div className="summary">
        <div>
          <i />
          {working} unstaged
        </div>
        <div>
          <i />
          {staged} staged
        </div>
        {working + staged === 0 && (
          <strong>
            <Check />
            Clean
          </strong>
        )}
      </div>
      <div className="timeline">
        {rows.map((row, i) => (
          <article key={row.ID} className={i === 0 ? "latest" : ""}>
            <div className="rail">
              <GitCommitHorizontal />
            </div>
            <div className="entry">
              <div className="subject">{row.Subject}</div>
              <div className="byline">
                <span className="avatar">{row.Author.slice(0, 1).toUpperCase()}</span>
                <span className="author">{row.Author}</span>
                <code>{row.ID.slice(0, 7)}</code>
                {i === 0 && <b>HEAD</b>}
              </div>
            </div>
          </article>
        ))}
      </div>
    </>
  )
}

function App() {
  const [name, setName] = useState("")
  const [data, setData] = useState<Snapshot>()
  const [message, setMessage] = useState("")
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState("")
  const [notice, setNotice] = useState<{ verb: Action; result: Receipt }>()
  useEffect(() => {
    const token = crypto.getRandomValues(new Uint32Array(4)).join("-")
    let last = 0
    const stop = Events.On("git:" + token, ({ data }) => {
      const [view, seq] = data as [Snapshot, number]
      if (seq <= last) return
      last = seq
      setData(view)
    })
    const receipt = Events.On("refreshed", ({ data }) => {
      const [verb, result] = data as [Action, Receipt]
      setNotice({ verb, result })
      setError(result.Warning)
    })
    Call.ByName("main.Git.Watch", token)
      .then(setName)
      .catch((e) => setError(String(e)))
    return () => {
      stop()
      receipt()
    }
  }, [])

  async function invoke(method: "Choose" | "History" | "Refresh" | "Apply", verb?: Action, path = "") {
    if (busy) return
    setBusy(true)
    setError("")
    try {
      if (method === "Apply") {
        await Call.ByName("main.Git.Apply", verb, path, message, data?.Version)
        if (verb === "commit") setMessage("")
      } else {
        await Call.ByName("main.Git." + method)
        if (method === "Refresh") setNotice(undefined)
      }
    } catch (e) {
      setError(String(e))
    } finally {
      setBusy(false)
    }
  }

  const files = data?.Status.Files ?? []
  const staged = files.filter((file) => file.Index !== ".")
  const working = files.filter((file) => file.Work !== ".")
  const blocked = busy || !data || data.Busy || !!data.Error
  const head = data?.Status.Head.slice(0, 7)
  const clean = files.length === 0
  return (
    <main>
      <header>
        <div className="mark">
          <GitFork />
        </div>
        <div className="name" title={name}>
          {name || "Soroi Git"}
        </div>
        <div className="branch">
          <GitBranch />
          {data?.Status.Branch}
        </div>
        <code key={head}>{head}</code>
        <span className="grow" />
        {!historyWindow && (
          <button
            className="icon"
            title="Open a trusted repository"
            disabled={busy}
            onClick={() => invoke("Choose")}
          >
            <FolderOpen />
          </button>
        )}
        <button className="icon" title="Refresh repository" disabled={busy} onClick={() => invoke("Refresh")}>
          <RefreshCw className={data?.Busy ? "spin" : ""} />
        </button>
      </header>
      <section>
        <div className="heading">
          <h1>{historyWindow ? "History" : "Changes"}</h1>
          {!historyWindow && <span className="count">{files.length}</span>}
          <span className="grow" />
          {historyWindow ? (
            <span className="live">
              <i />
              {data?.Error ? "Read failed" : data?.Busy ? "Syncing" : "Linked"}
            </span>
          ) : (
            <button id="history" disabled={busy} onClick={() => invoke("History")}>
              <History />
              Open history
            </button>
          )}
        </div>
        {!data?.Status.Head ? (
          <div className="empty">
            {data?.Error || error ? "Repository unavailable" : "Reading repository…"}
          </div>
        ) : historyWindow ? (
          <Timeline rows={data.Log ?? []} staged={staged.length} working={working.length} />
        ) : clean ? (
          <div className="empty clean" key={head}>
            <div className="success">
              <Check />
            </div>
            <h2>Working tree clean</h2>
            <span>
              <GitCommitHorizontal />
              HEAD <code>{head}</code>
            </span>
          </div>
        ) : (
          <>
            <div className="files">
              {files.map((file) => (
                <div className="file" key={file.Path}>
                  <FileCode2 />
                  <strong title={file.Path}>{file.Path}</strong>
                  {file.Work !== "." && (
                    <span className="pending">
                      {file.Work === "?" ? "New" : file.Work === "D" ? "Deleted" : "Modified"}
                    </span>
                  )}
                  {file.Index !== "." && (
                    <span className="staged">
                      <Check />
                      Staged
                    </span>
                  )}
                  <span className="grow" />
                  {file.Index !== "." && (
                    <button disabled={blocked} onClick={() => invoke("Apply", "unstage", file.Path)}>
                      <Minus />
                      Unstage
                    </button>
                  )}
                  {file.Work !== "." && (
                    <button
                      className="stage"
                      disabled={blocked}
                      onClick={() => invoke("Apply", "stage", file.Path)}
                    >
                      <Plus />
                      Stage
                    </button>
                  )}
                </div>
              ))}
            </div>
            <Patch text={data.Patch} />
            <form
              onSubmit={(e) => {
                e.preventDefault()
                if (!blocked && staged.length && message.trim()) invoke("Apply", "commit")
              }}
            >
              <input
                aria-label="Commit message"
                placeholder="Commit message"
                value={message}
                disabled={busy}
                onChange={(e) => setMessage(e.target.value)}
              />
              <button id="commit" disabled={blocked || !staged.length || !message.trim()}>
                <GitCommitHorizontal />
                Commit staged ({staged.length})
              </button>
            </form>
          </>
        )}
      </section>
      {(error || data?.Error) && (
        <aside role="alert">
          {error || data?.Error}
          {error && (
            <button onClick={() => setError("")}>
              <X />
            </button>
          )}
        </aside>
      )}
      <footer>
        <strong>
          <Activity />
          soroi
        </strong>
        {notice ? (
          <div className="after" key={notice.verb}>
            <span>After {notice.verb}</span>
            {notice.result.Refreshed.map((key) => (
              <b key={key}>
                <CircleCheck />
                {key === "index" ? "Staged diff" : key}
              </b>
            ))}
          </div>
        ) : (
          <span>{historyWindow ? "Watching status and history" : "Watching status and staged diff"}</span>
        )}
      </footer>
    </main>
  )
}

createRoot(document.getElementById("root")!).render(<App />)
