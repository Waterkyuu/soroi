const $ = (selector) => document.querySelector(selector);
const run = $("#run");
const models = ["retro", "runner", "court", "drift", "ridge"];
const visits = new Map();
for (const sku of models) {
  const row = document.createElement("div");
  row.className = "row";
  row.innerHTML = `<img src="retro.svg" alt="" class="${sku}"><label>${sku}</label><span><i></i></span><b>0</b>`;
  $("#visits").append(row);
  visits.set(sku, row);
}

function caption(title, highlight, description) {
  $("h1").textContent = title + " ";
  const emphasis = document.createElement("em");
  emphasis.textContent = highlight;
  $("h1").append(emphasis);
  $("p").textContent = description;
}

function display(frame, counts) {
  for (const [sku, row] of visits) {
    row.querySelector("b").textContent = counts[sku] || 0;
    row.querySelector("i").style.width = Math.min(100, 10 * (counts[sku] || 0)) + "%";
  }
  for (const key of ["Requests", "Reads", "Merged", "Hits", "Busy"]) {
    $("#" + key.toLowerCase()).textContent = frame[key];
  }
  $("#active").textContent = frame.Active + " / 2";
  $("#queued").textContent = frame.Queued + " / 1";
  document.querySelectorAll("#slots i").forEach((slot, i) => slot.classList.toggle("on", i < frame.Active));
  $("#queue i").classList.toggle("on", frame.Queued > 0);
  $('[role="status"]').textContent = frame.Completed + " of " + frame.Requests + " responses received";
}

// Replay samples collected by Go. Playback speed is independent of the catalog latency.
run.onclick = async () => {
  run.disabled = true;
  run.textContent = "Running…";
  $("progress").value = 0;
  const counts = {};
  display({ Requests: 0, Reads: 0, Merged: 0, Hits: 0, Busy: 0, Active: 0, Queued: 0, Completed: 0 }, counts);
  caption("A link to", "Retro.", "Starting a fresh server and sending overlapping product requests over localhost.");
  try {
    const response = await fetch("/replay", { method: "POST" });
    if (!response.ok) throw new Error(await response.text());
    const frames = await response.json();
    let previous = { Requests: 0, Busy: 0 };
    for (const [index, f] of frames.entries()) {
      if (f.Requests > previous.Requests) counts[f.SKU] = (counts[f.SKU] || 0) + 1;
      display(f, counts);
      $("progress").value = (index + 1) / frames.length;
      let delay = 550;
      if (f.Busy > previous.Busy) {
        caption("Queue full.", "HTTP 503.", "The handler rejects excess work and sends Retry-After. Existing reads continue.");
        delay = 1900;
      } else if (f.Hits > 0) {
        caption("Fresh details.", "Cache hit.", "Later visitors reuse product data for one minute without taking a read slot.");
      } else if (f.Queued) {
        caption("Two reads.", "One waiting.", "A new product waits for a slot. Requests for the same product can still join.");
        delay = 1300;
      } else if (f.Active === 2) {
        caption("Two products.", "Two slots.", "Different products can load in parallel. The executor limits source calls.");
      } else {
        caption("Same product.", "One read.", "Visitors opening Retro together share a catalog lookup keyed by SKU.");
      }
      previous = f;
      await new Promise((resolve) => setTimeout(resolve, delay));
    }
    caption(previous.Requests + " requests.", previous.Reads + " catalog reads.",
      `${previous.Merged} joined an active read, ${previous.Hits} hit the cache and ${previous.Busy} received HTTP 503.`);
    $('[role="status"]').textContent = "Replay complete";
  } catch (error) {
    $('[role="status"]').textContent = error.message;
  } finally {
    run.disabled = false;
    run.textContent = "Run again";
  }
};
