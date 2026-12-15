"use client"

import { memo, useEffect, useRef, useState, type PointerEvent } from "react"

const duration = 24_000
const track = "/api/waveform"
type Span = { start: number; end: number }
type View = { peaks: number[]; scans: number; hits: number; merged: number }

function timestamp(ms: number) {
  return "00:" + (ms / 1000).toFixed(3).padStart(6, "0")
}

function offset(event: PointerEvent<HTMLDivElement>) {
  const rect = event.currentTarget.getBoundingClientRect()
  return Math.max(0, Math.min(1, (event.clientX - rect.left) / rect.width))
}

function useWaveform(start: number, end: number, bins: number) {
  const [view, setView] = useState<View>()
  const [failed, setFailed] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    setFailed(false)
    fetch(`${track}?start=${start}&end=${end}&bins=${bins}`, { signal: controller.signal })
      .then((res) => {
        if (!res.ok) throw new Error("Waveform unavailable")
        return res.json()
      })
      .then((data) => {
        if (!controller.signal.aborted) setView(data)
      })
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true)
      })
    return () => controller.abort()
  }, [start, end, bins])
  return { view, failed }
}

// The playhead moves independently of the peak geometry.
const Wave = memo(function Wave({ peaks }: { peaks?: number[] }) {
  if (!peaks) return null
  const d = peaks
    .map((peak, i) => {
      const h = Math.max(0.6, (peak / 32768) * 48)
      return `M${i + 0.5} ${50 - h}v${2 * h}`
    })
    .join("")
  return (
    <svg
      className="wave"
      viewBox={`0 0 ${peaks.length} 100`}
      preserveAspectRatio="none"
      aria-hidden="true"
    >
      <path d={d} stroke="currentColor" strokeWidth=".78" strokeLinecap="round" />
    </svg>
  )
})

const icons = {
  play: "M6 4L20 12L6 20Z",
  pause: "M6 4H10V20H6ZM14 4H18V20H14Z",
  back: "M5 5V19M19 5L8 12L19 19Z",
  loop: "M16 2L20 6L16 10M20 6H8A5 5 0 0 0 3 11M8 22L4 18L8 14M4 18H16A5 5 0 0 0 21 13",
  save: "M12 3V16M7 11L12 16L17 11M4 16V20H20V16",
  minus: "M5 12H19",
  plus: "M5 12H19M12 5V19",
  clear: "M6 6L18 18M6 18L18 6",
}
function Icon({ name }: { name: keyof typeof icons }) {
  return (
    <svg viewBox="0 0 24 24" aria-hidden="true" width="20" height="20">
      <path
        d={icons[name]}
        fill={name === "play" || name === "pause" ? "currentColor" : "none"}
        stroke="currentColor"
        strokeWidth="1.9"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  )
}

export default function Editor() {
  const audio = useRef<HTMLAudioElement>(null)
  const anchor = useRef<number | null>(null)
  const [zoom, setZoom] = useState(2)
  const [preview, setPreview] = useState<number | null>(null)
  const [start, setStart] = useState(0)
  const [position, setPosition] = useState(0)
  const [selection, setSelection] = useState<Span | null>(null)
  const [playing, setPlaying] = useState(false)
  const [loop, setLoop] = useState(false)
  const [audioError, setAudioError] = useState(false)
  const width = duration / zoom
  const end = start + width
  const overview = useWaveform(0, duration, 180)
  const detail = useWaveform(start, end, 480)
  const from = selection?.start ?? 0
  const to = selection?.end ?? duration
  const pct = (ms: number) => ((ms - start) / width) * 100 + "%"
  const center = (ms: number, span = width) =>
    Math.max(0, Math.min(duration - span, Math.round(ms - span / 2)))

  function seek(ms: number, follow = true) {
    if (!audio.current) return
    audio.current.currentTime = ms / 1000
    setPosition(ms)
    if (follow && (ms < start || ms >= end)) setStart(center(ms))
  }

  function toggle() {
    const player = audio.current!
    if (!player.paused) return player.pause()
    if (position < from || position >= to) seek(from)
    setAudioError(false)
    player.play().catch(() => setAudioError(true))
  }

  useEffect(() => {
    if (!playing) return
    const player = audio.current!
    let frame: number
    function tick() {
      let ms = Math.round(player.currentTime * 1000)
      if (ms >= to) {
        ms = loop ? from : to
        if (!loop) player.pause()
        player.currentTime = ms / 1000
      }
      setPosition(ms)
      if (ms >= end && ms < to) setStart(Math.min(ms, duration - width))
      if (ms < start) setStart(ms)
      if (!player.paused) frame = requestAnimationFrame(tick)
    }
    frame = requestAnimationFrame(tick)
    return () => cancelAnimationFrame(frame)
  }, [playing, from, to, loop, start, end, width])

  function changeZoom(next: number) {
    const focus = selection ? (from + to) / 2 : position
    setZoom(next)
    setStart(center(focus, duration / next))
  }

  function select(event: PointerEvent<HTMLDivElement>) {
    const ms = start + Math.round(offset(event) * width)
    if (event.type === "pointerdown") {
      audio.current?.pause()
      event.currentTarget.setPointerCapture(event.pointerId)
      anchor.current = ms
      setSelection(null)
      seek(ms, false)
    } else if (anchor.current !== null) {
      const a = Math.min(anchor.current, ms)
      const b = Math.max(anchor.current, ms)
      setSelection(b - a >= 20 ? { start: a, end: b } : null)
      if (event.type === "pointerup") {
        anchor.current = null
        seek(a)
      }
    }
  }

  function navigate(event: PointerEvent<HTMLDivElement>) {
    if (event.type === "pointerdown") {
      audio.current?.pause()
      event.currentTarget.setPointerCapture(event.pointerId)
    }
    if (!event.currentTarget.hasPointerCapture(event.pointerId)) return
    const ms = Math.round(offset(event) * duration)
    // Preview the window while dragging. Fetch one new view only on release.
    if (event.type !== "pointerup") {
      setPreview(center(ms))
      return
    }
    setPreview(null)
    setStart(center(ms))
    if (ms < from || ms >= to) setSelection(null)
    seek(ms, false)
  }

  const scans = Math.max(overview.view?.scans ?? 0, detail.view?.scans ?? 0)
  const hits = Math.max(overview.view?.hits ?? 0, detail.view?.hits ?? 0)
  const merged = Math.max(overview.view?.merged ?? 0, detail.view?.merged ?? 0)
  const error = overview.failed || detail.failed || audioError
  return (
    <main>
      <header>
        <strong>soroi</strong>
        <span>/</span> Waveform editor
        <small>
          Next.js <i>+</i> Go route
        </small>
      </header>
      <audio
        ref={audio}
        src={track + "?format=wav"}
        preload="auto"
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
        onEnded={() => {
          if (loop) {
            seek(from)
            audio.current!.play().catch(() => setAudioError(true))
          } else setPosition(to)
        }}
        onError={() => setAudioError(true)}
      />
      <section aria-label="Audio transport">
        <div className="cover" aria-hidden="true" />
        <div className="metadata">
          <h1>Afterglow</h1>
          <small>120 BPM · 24 kHz · Mono</small>
        </div>
        <div className="transport">
          <button aria-label="Return to start" onClick={() => seek(from)}>
            <Icon name="back" />
          </button>
          <button className="play" aria-label={playing ? "Pause" : "Play"} onClick={toggle}>
            <Icon name={playing ? "pause" : "play"} />
          </button>
          <button aria-label="Loop" aria-pressed={loop} onClick={() => setLoop(!loop)}>
            <Icon name="loop" />
          </button>
          <time>{timestamp(position)}</time>
        </div>
        <a
          download={selection ? "afterglow-clip.wav" : "afterglow.wav"}
          href={`${track}?format=wav&start=${from}&end=${to}`}
        >
          <Icon name="save" />
          {selection ? "Export clip" : "Export WAV"}
        </a>
      </section>
      <article>
        <div className="ruler">
          {Array.from({ length: 9 }, (_, i) => (
            <span key={i}>{Number(((start + (width * i) / 8) / 1000).toFixed(2))}s</span>
          ))}
        </div>
        <div
          className="editor"
          role="slider"
          tabIndex={0}
          aria-label="Playback position"
          aria-valuemin={0}
          aria-valuemax={duration}
          aria-valuenow={position}
          aria-valuetext={timestamp(position)}
          onKeyDown={(e) => {
            if (e.key === " ") {
              e.preventDefault()
              toggle()
            }
            if (e.key === "ArrowLeft" || e.key === "ArrowRight") {
              e.preventDefault()
              const next = Math.max(
                0,
                Math.min(duration, position + (e.key === "ArrowLeft" ? -100 : 100)),
              )
              audio.current?.pause()
              if (e.shiftKey) {
                const fixed = selection && position === from ? to : selection ? from : position
                setSelection(
                  fixed === next ? null : { start: Math.min(fixed, next), end: Math.max(fixed, next) },
                )
              } else if (next < from || next >= to) setSelection(null)
              seek(next)
            }
          }}
          onPointerDown={select}
          onPointerMove={select}
          onPointerUp={select}
          onLostPointerCapture={() => {
            anchor.current = null
          }}
        >
          <Wave peaks={detail.view?.peaks} />
          {selection && (
            <div
              className="selection"
              style={{ left: pct(from), width: ((to - from) / width) * 100 + "%" }}
            />
          )}
          <div className="head" style={{ left: pct(position) }} />
        </div>
        <div
          className="overview"
          aria-label="Track overview"
          onPointerDown={navigate}
          onPointerMove={navigate}
          onPointerUp={navigate}
          onLostPointerCapture={() => setPreview(null)}
        >
          <Wave peaks={overview.view?.peaks} />
          <div
            className="window"
            style={{ left: ((preview ?? start) / duration) * 100 + "%", width: 100 / zoom + "%" }}
          />
          <div className="head" style={{ left: (position / duration) * 100 + "%" }} />
        </div>
        <div className="tools">
          {selection ? (
            <>
              <b>Selection</b>
              <time>
                {timestamp(from)} – {timestamp(to)}
              </time>
              <button aria-label="Clear selection" onClick={() => setSelection(null)}>
                <Icon name="clear" />
              </button>
            </>
          ) : (
            <span>Drag to select a clip · Click to seek</span>
          )}
          <div className="zoom">
            <button aria-label="Zoom out" disabled={zoom === 1} onClick={() => changeZoom(zoom / 2)}>
              <Icon name="minus" />
            </button>
            {zoom}×
            <button aria-label="Zoom in" disabled={zoom === 16} onClick={() => changeZoom(zoom * 2)}>
              <Icon name="plus" />
            </button>
          </div>
        </div>
      </article>
      {error && <p role="alert">Audio or waveform unavailable. Reload to retry.</p>}
      <footer>
        <div>
          <b>soroi.Fetch</b>
          <small>Go process · afterglow-v1</small>
        </div>
        <dl>
          <div>
            <dt>Peak scans</dt>
            <dd>{scans}</dd>
          </div>
          <div>
            <dt>Joined</dt>
            <dd>{merged}</dd>
          </div>
          <div>
            <dt>Cache hits</dt>
            <dd>{hits}</dd>
          </div>
        </dl>
      </footer>
    </main>
  )
}
