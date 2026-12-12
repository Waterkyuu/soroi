const $ = (selector) => document.querySelector(selector);
const chapters = [...document.querySelectorAll("nav button")];
const play = $("#play");
const duration = 4000;
const total = duration * chapters.length;
const lime = "#c0fb68",
  violet = "#acafff",
  amber = "#ff9a76",
  muted = "#414750";
let stages = [];
let elapsed = 0;
let frame = 0;
let previous = 0;
let current = -1;

function story(r) {
  return [
    {
      api: "soroi.Fetch",
      title: r.Requests + " requests.",
      highlight: r.Reads + " read.",
      caption: "One shopper starts a stock check. Everyone else joins the same request.",
      values: [r.Requests, r.Merged, r.Reads],
      names: ["HTTP requests", "Merged", "Source reads"],
      labels: ["GET /stock/retro", "soroi.Fetch", "Inventory store"],
    },
    {
      api: "soroi.Executor",
      title: "Two slots full.",
      highlight: "HTTP " + r.Busy,
      caption: "Retro and Runner use both slots. Court gets rejected before it reaches the store.",
      values: ["Court", r.Active + " / 2", r.Busy],
      names: ["New request", "Active reads", "HTTP status"],
      labels: ["GET /stock/court", "MaxQueued = 0", "ErrQueueFull"],
      color: amber,
    },
    {
      api: "soroi.Executor",
      title: "Slots freed.",
      highlight: "HTTP " + r.Retry,
      caption: "Both reads finish. The client retries Court and gets the stock count.",
      values: ["Court", r.Retry, r.CourtStock],
      names: ["Client retry", "HTTP status", "Boards in stock"],
      labels: ["GET /stock/court", "Slot available", "Inventory store"],
    },
    {
      api: "soroi.Set",
      title: r.Requests + " buyers.",
      highlight: r.Sold + " sold.",
      caption: "A lock protects each SKU. Every sale updates the cache.",
      values: [r.Requests, r.Declined, r.Sold],
      names: ["Checkouts", "Declined", "Purchases"],
      labels: ["POST /buy/retro", "409 Conflict", "201 Created"],
    },
    {
      api: "soroi.Fetch",
      title: r.Hits + " hits.",
      highlight: "No extra reads.",
      caption: "Every stock check returns zero boards directly from cache.",
      values: [r.Requests, r.Hits, r.Extra],
      names: ["HTTP requests", "Cache hits", "Extra reads"],
      labels: ["GET /stock/retro", "soroi cache", "Inventory store"],
    },
  ];
}

function group(id, markup) {
  $("#" + id).innerHTML = markup;
}

// Cells represent requests. Their order illustrates the totals, not arrival timestamps.
function draw(index, data) {
  const single = index === 1 || index === 2;
  const cache = index === 4;
  const buying = index === 3;
  const count = single ? 1 : data.values[0];
  const color = data.color || lime;
  let cells = "",
    lines = "";
  if (single) {
    cells =
      '<rect x="132" y="43" width="78" height="56" rx="12" fill="#32364a" stroke="#acafff"/><path d="M155 71h32m-12-12 12 12-12 12" stroke="#acafff" stroke-width="4" fill="none"/>';
  } else {
    for (let i = 0; i < count; i++) {
      const fill = buying && i >= data.values[2] ? muted : buying ? lime : violet;
      cells += `<rect x="${113 + (i % 10) * 12}" y="${13 + Math.floor(i / 10) * 12}" width="9" height="9" rx="2" fill="${fill}" class="pop" style="--delay:${i * 9}ms"/>`;
    }
  }
  group("people", cells);

  function wire(path, stroke, animate = true) {
    lines += `<path d="${path}" stroke="${stroke}" opacity=".25"/>`;
    if (animate) lines += `<path class="dash" d="${path}" stroke="${stroke}"/>`;
  }
  if (buying) {
    wire("M247 17 H811 Q848 17 864 46 T899 71", lime);
    wire("M247 81 H477", muted);
  } else {
    for (let i = single ? 0 : -4; i <= (single ? 0 : 4); i++) {
      wire(`M247 ${71 + i * 13} C368 ${71 + i * 13} 390 71 474 71`, violet);
    }
    wire("M666 71 H899", cache ? muted : color, !cache);
  }
  if (cache) lines += '<path d="M772 58v26m9-26v26" stroke="#747c8a" stroke-width="4"/>';
  $("#wires").setAttribute("fill", "none");
  $("#wires").setAttribute("stroke-width", "2");
  group("wires", lines);

  const hub = single
    ? ["Retro", "Runner"]
        .map(
          (
            name,
            i,
          ) => `<rect x="484" y="${19 + 57 * i}" rx="10" width="172" height="46" stroke="${index === 1 || !i ? violet : muted}" fill="#22242f"/>
      <text x="570" y="${49 + 57 * i}" text-anchor="middle" fill="#e1e2ff" font-family="monospace" font-size="19">${index === 1 ? name : i ? "Free" : "Court"}</text>`,
        )
        .join("")
    : `<rect x="492" y="22" width="156" height="98" rx="21" fill="#242439" stroke="${violet}"/>
       <path d="M535 54l35-17 35 17-35 17zM535 71l35 17 35-17M535 88l35 17 35-17" stroke="${violet}" stroke-width="5" stroke-linecap="round" stroke-linejoin="round" fill="none"/>`;
  group(
    "center",
    buying
      ? '<g fill="#262c35" stroke="#acafff" stroke-width="4" stroke-linecap="round"><circle cx="570" cy="81" r="41"/><path d="M555 66l30 30m0-30-30 30"/></g>'
      : hub,
  );
  const store =
    '<path d="M927 42v58a42 14 0 0 0 84 0V42M927 71a42 14 0 0 0 84 0"/><ellipse cx="969" cy="42" rx="42" ry="14"/>';
  const symbol =
    index === 1 || buying
      ? `<circle cx="969" cy="71" r="41"/><path d="${buying ? "M948 72l15 15 27-31" : "M954 56l30 30m0-30-30 30"}"/>`
      : store;
  group(
    "target",
    `<g class="pop" style="--delay:300ms" fill="${cache ? "#1b1f24" : index === 1 ? "#392722" : "#263520"}" stroke="${cache ? "#656c75" : color}" stroke-width="4" stroke-linecap="round" stroke-linejoin="round">${symbol}</g>`,
  );
}

function stock(left, initial) {
  $("#left").textContent = left ? left + " left" : "Sold out";
  $("#gauge").innerHTML = "<i></i>".repeat(left) + '<i class="empty"></i>'.repeat(initial - left);
}

function metrics(data) {
  document.querySelectorAll(".metrics div").forEach((div, i) => {
    div.querySelector("b").textContent = data.values[i];
    div.querySelector("small").textContent = data.names[i];
    document.querySelectorAll("code")[i].textContent = data.labels[i];
  });
}

function show(index) {
  const step = stages[index];
  current = index;
  $("main").style.setProperty("--accent", step.color || lime);
  $("#eyebrow").textContent = "0" + (index + 1) + "  /  " + step.api;
  $("#title").textContent = step.title + " ";
  const highlight = document.createElement("em");
  highlight.textContent = step.highlight;
  $("#title").append(highlight);
  $("#caption").textContent = step.caption;
  const sold = stages[3].values[2];
  stock(index < 3 ? sold + step.remaining : step.remaining, sold + step.remaining);
  metrics(step);
  draw(index, step);
  chapters.forEach((item, i) => item.setAttribute("aria-current", String(index === i)));
}

function render() {
  const index = Math.min(Math.floor(elapsed / duration), chapters.length - 1);
  if (index !== current) show(index);
  chapters.forEach((item, i) =>
    item.style.setProperty("--pct", Math.max(0, Math.min(1, elapsed / duration - i)) * 100 + "%"),
  );
  $("time").textContent = "00:" + String(Math.floor(elapsed / 1000)).padStart(2, "0") + " / 00:20";
}

function stop() {
  cancelAnimationFrame(frame);
  frame = 0;
  play.textContent = elapsed >= total ? "Run again" : "Resume";
  play.classList.remove("playing");
  document.body.classList.add("paused");
  $("#status").textContent = elapsed >= total ? "Replay complete" : "Paused";
}

function tick(now) {
  elapsed = Math.min(total, elapsed + Math.max(0, now - previous));
  previous = now;
  render();
  if (elapsed >= total) stop();
  else frame = requestAnimationFrame(tick);
}

function start() {
  document.body.classList.remove("paused");
  play.classList.add("playing");
  play.textContent = "Pause";
  $("#status").textContent = "Playing measured HTTP results";
  previous = performance.now();
  tick(previous);
}

function controls(disabled) {
  for (const control of [...chapters, $("#restart")]) control.disabled = disabled;
}

play.onclick = async () => {
  if (frame) return stop();
  if (stages.length && elapsed < total) return start();
  play.disabled = true;
  controls(true);
  $("#status").textContent = "Running localhost requests…";
  try {
    const res = await fetch("/replay", { method: "POST" });
    if (!res.ok) throw new Error(await res.text());
    const report = await res.json();
    stages = story(report).map((item) => ({ ...item, remaining: report.Remaining }));
    current = -1;
    elapsed = 0;
    controls(false);
    start();
  } catch (error) {
    $("#status").textContent = error.message;
    play.textContent = "Try again";
  } finally {
    play.disabled = false;
  }
};

$("#restart").onclick = () => {
  stop();
  elapsed = 0;
  current = -1;
  start();
};
chapters.forEach(
  (item, i) =>
    (item.onclick = () => {
      elapsed = i * duration;
      render();
      if (!frame) stop();
    }),
);
$("#screen").onclick = () =>
  document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen();
if (!document.fullscreenEnabled) $("#screen").hidden = true;
document.addEventListener("visibilitychange", () => {
  if (document.hidden && frame) stop();
});

stock(10, 10);
const intro = {
  values: [100, "—", "—"],
  names: ["Shoppers", "Merged", "Source reads"],
  labels: ["GET /stock/retro", "soroi.Fetch", "Inventory store"],
};
metrics(intro);
draw(0, intro);
