const $ = (selector) => document.querySelector(selector);
const skus = ["retro", "runner", "retro", "court", "runner", "retro"];
const keys = [...new Set(skus)];
const play = $("#play");
const diagram = $(".diagram");
$("#args").textContent = skus.map((sku) => JSON.stringify(sku)).join(", ");

// The diagram uses only the fixed query inputs. Response values are inserted as text.
$("#fields").innerHTML = skus
  .map((sku) => `<div class="row ${sku}"><img src="retro.svg" alt=""/>${sku}<span>—</span></div>`)
  .join("");
$("#keys").innerHTML = keys
  .map((sku) => `<div class="row ${sku}">${sku}<span>×${skus.filter((s) => s === sku).length}</span></div>`)
  .join("");

const keyY = (sku) => 50 + keys.indexOf(sku) * 100;
$(".diagram > svg").innerHTML =
  skus
    .map((sku, i) => {
      const y = 25 + i * 50;
      return `<path class="link collect ${sku}" d="M260 ${y} C345 ${y} 345 ${keyY(sku)} 430 ${keyY(sku)}"/>`;
    })
    .join("") +
  keys.map((sku) => `<path class="link bulk" d="M630 ${keyY(sku)} C715 ${keyY(sku)} 715 150 760 150"/>`).join("") +
  '<path class="link bulk" d="M760 150H800"/>';

function stage(index, title, highlight, caption) {
  diagram.dataset.step = index;
  $("h1").textContent = title + " ";
  const emphasis = document.createElement("em");
  emphasis.textContent = highlight;
  $("h1").append(emphasis);
  $("p").textContent = caption;
}

const wait = (ms = 2600) => new Promise((resolve) => setTimeout(resolve, ms));
const fields = document.querySelectorAll("#fields span");
diagram.dataset.step = 0;
play.onclick = async () => {
  play.disabled = true;
  play.textContent = "Running";
  fields.forEach((field) => (field.textContent = "—"));
  $("#store strong").textContent = "Ready";
  $("#status").textContent = "Sending query";
  stage(0, "One query.", "Six stock fields.", "Each board asks for its own stock count. Three rows ask for Retro.");
  try {
    const response = await fetch("/graphql", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ query: $("code").textContent }),
    });
    if (!response.ok) throw new Error(await response.text());
    const { data, errors, extensions } = await response.json();
    if (errors?.length) throw new Error(errors[0].message);
    const { batches, keys } = extensions;
    const count = batches === 1 ? "1 batch" : batches + " batches";
    const summary = `${data.boards.length} fields  /  ${keys} unique SKUs  /  ${count}`;
    $("#status").textContent = "Replaying GraphQL results";
    await wait();
    stage(1, "Six fields.", keys + " unique SKUs.", "LoadMany groups repeated keys and keeps each field’s position.");
    await wait();
    $("#store strong").textContent = count;
    stage(2, keys + " unique SKUs.", count + ".", "The inventory callback receives Retro, Runner and Court together.");
    await wait();
    stage(3, "One result per SKU.", "Six answers.", "Each stock count goes back to every matching row in the original order.");
    for (const [i, board] of data.boards.entries()) {
      await wait(300);
      fields[i].textContent = board.stock;
    }
    await wait();
    stage(4, data.boards.length + " stock fields.", count + ".", "A new request gets a fresh loader. Run the query again to read the latest inventory.");
    $("#status").textContent = summary;
  } catch (error) {
    stage(0, "Query failed.", "Try again.", error.message);
    $("#status").textContent = "No results";
  } finally {
    play.disabled = false;
    play.textContent = "Run again";
  }
};
