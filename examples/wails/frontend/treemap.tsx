import { useState } from "react"
import { Archive, Film, Image, Music2, FileText, FileCode2, Package, type LucideIcon } from "lucide-react"
import { size, type Item } from "./disk"

const types: Record<string, [string, LucideIcon]> = {
  Video: ["#7d9dfd", Film],
  Images: ["#64d3c4", Image],
  Archives: ["#b69afb", Archive],
  Audio: ["#f8b174", Music2],
  Documents: ["#f48d9f", FileText],
  Code: ["#c6da7a", FileCode2],
  Other: ["#97aec6", Package],
}
type Box = { x: number; y: number; w: number; h: number }
type Tile = Box & Item

// Split the longer axis near half the total weight so each region keeps its share of the area.
function layout(items: Item[], box: Box): Tile[] {
  if (!items.length) return []
  if (items.length === 1) return [{ ...items[0], ...box }]
  const total = items.reduce((sum, item) => sum + item.Bytes, 0)
  let left = items[0].Bytes
  let cut = 1
  while (cut < items.length - 1 && left + items[cut].Bytes / 2 < total / 2) {
    left += items[cut++].Bytes
  }
  const { x, y, w, h } = box
  const ratio = left / total
  const a = w >= h ? { ...box, w: w * ratio } : { ...box, h: h * ratio }
  const b = w >= h ? { ...box, x: x + a.w, w: w - a.w } : { ...box, y: y + a.h, h: h - a.h }
  return [...layout(items.slice(0, cut), a), ...layout(items.slice(cut), b)]
}

export function Treemap({ items, total }: { items: Item[]; total: number }) {
  const [focus, setFocus] = useState("")
  const tiles = layout(
    items.filter((i) => i.Bytes > 0),
    { x: 0, y: 0, w: 560, h: 232 },
  )
  return (
    <div className="map-layout" onMouseLeave={() => setFocus("")}>
      <svg viewBox="0 0 560 232" role="img" aria-label="Logical bytes by file type">
        <defs>
          <linearGradient id="shine" x2="1" y2="1">
            <stop stopColor="white" stopOpacity=".17" />
            <stop offset="1" stopColor="#121530" stopOpacity=".12" />
          </linearGradient>
        </defs>
        {tiles.map(({ Path: name, Bytes, x, y, w, h }) => {
          const [color, Icon] = types[name]
          const wide = w > Math.max(86, 28 + name.length * 8) && h > 57
          return (
            <g
              key={name}
              transform={`translate(${x + 2},${y + 2})`}
              opacity={!focus || focus === name ? 1 : 0.38}
              onMouseEnter={() => setFocus(name)}
            >
              <title>
                {name} · {size(Bytes)}
              </title>
              <rect width={Math.max(0, w - 4)} height={Math.max(0, h - 4)} rx="7" fill={color} />
              <rect width={Math.max(0, w - 4)} height={Math.max(0, h - 4)} rx="7" fill="url(#shine)" />
              {w > 48 && h > (wide ? 76 : 37) && <Icon x="12" y="11" width="17" height="17" color="#14182b" />}
              {wide && (
                <text x="12" y={h - 32} fontSize="14" fontWeight="650">
                  {name}
                </text>
              )}
              {wide && (
                <text x="12" y={h - 15} fontSize="12">
                  {size(Bytes)}
                </text>
              )}
            </g>
          )
        })}
        {!total && (
          <text x="280" y="116" textAnchor="middle" fill="#9ea7b6">
            No file data
          </text>
        )}
      </svg>
      <div className="legend">
        {items.map((i) => (
          <div key={i.Path} onMouseEnter={() => setFocus(i.Path)}>
            <i style={{ background: types[i.Path][0] }} />
            <span>{i.Path}</span>
            <strong>{size(i.Bytes)}</strong>
            <small>{total ? Math.round((i.Bytes / total) * 100) : 0}%</small>
          </div>
        ))}
      </div>
    </div>
  )
}
