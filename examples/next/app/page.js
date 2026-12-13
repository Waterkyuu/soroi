"use client"

import { useEffect, useState } from "react"

export default function FractalLab() {
  const [request, setRequest] = useState({ preset: "spiral" })
  const [result, setResult] = useState(null)
  const [error, setError] = useState(false)
  const pending = !error && result?.request !== request

  useEffect(() => {
    const controller = new AbortController()
    async function load() {
      const url = "/api/fractal?preset=" + request.preset
      const images = await Promise.all(Array.from({ length: 10 }, async () => {
        const response = await fetch(url, { cache: "no-store", signal: controller.signal })
        if (!response.ok) throw new Error("Render failed")
        return { headers: response.headers, blob: await response.blob() }
      }))
      // Responses may arrive out of order. All three client counters are cumulative.
      const latest = name => Math.max(...images.map(image => Number(image.headers.get(name))))
      if (!controller.signal.aborted) {
        setResult({
          request,
          src: URL.createObjectURL(images[0].blob),
          renders: latest("X-Soroi-Loads"),
          merged: latest("X-Soroi-Merged"),
          hits: latest("X-Soroi-Hits"),
        })
      }
    }
    load().catch(() => {
      if (!controller.signal.aborted) setError(true)
    })
    return () => controller.abort()
  }, [request])

  useEffect(() => () => {
    if (result) URL.revokeObjectURL(result.src)
  }, [result])

  function send(preset) {
    setError(false)
    setRequest({ preset })
  }

  return (
    <main>
      <header><strong>soroi</strong><span>Next.js / Go route</span></header>
      <section>
        <figure>
          {result && <img src={result.src} alt={result.request.preset + " Julia set"} />}
          <figcaption>
            <span>Julia set / {result?.request.preset ?? request.preset}</span>
            <span>1080 × 840</span>
          </figcaption>
        </figure>
        <article>
          <h1>Fractal lab</h1>
          <p>Each preset sends ten requests to a Go route. Repeat a batch to see soroi reuse the same PNG.</p>
          <div className="presets">
            {["spiral", "coral", "lace"].map(preset => (
              <button key={preset} aria-pressed={request.preset === preset}
                disabled={pending} onClick={() => send(preset)}>{preset}</button>
            ))}
          </div>
          <button className="send" disabled={pending} onClick={() => send(request.preset)}>
            {pending ? "Requesting…" : "Send 10 requests"} <span aria-hidden="true">→</span>
          </button>
          {error && <p role="alert">Request failed. Try again or check the Next.js server.</p>}
          <dl aria-live="polite">
            <div><dt>Renders</dt><dd>{result?.renders ?? "–"}</dd></div>
            <div><dt>Merged</dt><dd>{result?.merged ?? "–"}</dd></div>
            <div><dt>Cache hits</dt><dd>{result?.hits ?? "–"}</dd></div>
          </dl>
          <small>Go process totals · Fresh for 60 seconds</small>
        </article>
      </section>
    </main>
  )
}
