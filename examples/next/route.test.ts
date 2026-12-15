import assert from "node:assert/strict"
import test from "node:test"

const base = process.env.BASE_URL || "http://localhost:3000"
const url = (params: string) => new URL("/api/waveform?" + params, base)

test("overview, zoom and navigation reuse an analysis through Next.js", async () => {
  const views = await Promise.all(
    ["bins=128", "start=3000&end=6000&bins=512"].map(async (params) => {
      const response = await fetch(url(params))
      assert.equal(response.status, 200)
      return response.json()
    }),
  )
  assert.deepEqual(
    views.map((v) => v.peaks.length),
    [128, 512],
  )
  const zoom = await (await fetch(url("start=3000&end=6000&bins=256"))).json()
  assert.equal(zoom.duration, 24000)
  assert.equal(zoom.scans, views[0].scans)
  assert.equal(zoom.scans, views[1].scans)
  assert.ok(zoom.hits > Math.max(...views.map((v) => v.hits)))
  assert.ok(zoom.peaks.some((v: number) => v > 0))
  for (const [i, peak] of zoom.peaks.entries()) {
    assert.equal(peak, Math.max(views[1].peaks[i * 2], views[1].peaks[i * 2 + 1]))
  }
})

test("the WAV export contains exactly the selected part of the playback track", async () => {
  const full = Buffer.from(await (await fetch(url("format=wav"))).arrayBuffer())
  const response = await fetch(url("format=wav&start=4000&end=6500"))
  assert.match(response.headers.get("content-type") ?? "", /audio\/wav/)
  const clip = Buffer.from(await response.arrayBuffer())
  assert.equal(clip.toString("ascii", 0, 4), "RIFF")
  assert.equal(clip.readUInt32LE(4), clip.length - 8)
  assert.equal(clip.readUInt32LE(40), 2500 * 48)
  assert.deepEqual(clip.subarray(44), full.subarray(44 + 4000 * 48, 44 + 6500 * 48))
})

test("invalid viewport and unsupported methods are rejected", async () => {
  assert.equal((await fetch(url("start=20&end=10"))).status, 400)
  assert.equal((await fetch(url("bins=128"), { method: "POST" })).status, 405)
})
