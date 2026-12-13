import assert from "node:assert/strict"
import test from "node:test"

const base = process.env.BASE_URL || "http://localhost:3000"
const url = new URL("/api/fractal?preset=spiral", base)

test("Next.js sends concurrent requests through the same Go client", async () => {
  // Sample the counters on a different key so this check also works on a warm server.
  const before = await fetch(new URL("/api/fractal?preset=coral", base))
  assert.equal(before.status, 200)
  await before.arrayBuffer()

  const responses = await Promise.all(Array.from({ length: 10 }, () => fetch(url)))
  const images = await Promise.all(
    responses.map(async (response) => {
      assert.equal(response.status, 200)
      assert.equal(response.headers.get("content-type"), "image/png")
      assert.match(response.headers.get("cache-control") ?? "", /no-store/)
      return Buffer.from(await response.arrayBuffer())
    }),
  )
  assert.equal(images[0].toString("hex", 0, 8), "89504e470d0a1a0a")
  for (const image of images) assert.deepEqual(image, images[0])

  function delta(name: string) {
    const read = (response: Response) => {
      const value = response.headers.get(name)
      assert.match(value ?? "", /^[0-9]+$/)
      return Number(value)
    }
    return Math.max(...responses.map(read)) - read(before)
  }
  const renders = delta("X-Soroi-Loads")
  assert.ok(renders === 0 || renders === 1)
  assert.equal(delta("X-Soroi-Hits") + delta("X-Soroi-Merged"), 10 - renders)
})

test("the route rejects unknown presets and unsupported methods", async () => {
  assert.equal((await fetch(new URL("/api/fractal?preset=invalid", base))).status, 400)
  assert.equal((await fetch(url, { method: "POST" })).status, 405)
})
