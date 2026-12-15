const $ = (selector) => document.querySelector(selector);
const run = $("#run");
const wait = () => new Promise((resolve) => setTimeout(resolve, 2400));

async function query(document) {
  const response = await fetch("/graphql", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ query: document }),
  });
  if (!response.ok) throw new Error(await response.text());
  const result = await response.json();
  if (result.errors?.length) throw new Error(result.errors[0].message);
  return result;
}

function cards(products) {
  $("#cards").replaceChildren();
  for (const product of products) {
    const card = document.createElement("div");
    card.className = "card";
    card.innerHTML = '<img src="retro.svg" alt=""><span>—</span>';
    card.querySelector("img").className = product.sku;
    card.append(product.name);
    $("#cards").append(card);
  }
}

function stage(index, title, highlight, description) {
  $("progress").value = index;
  $("h1").textContent = title + " ";
  const emphasis = document.createElement("em");
  emphasis.textContent = highlight;
  $("h1").append(emphasis);
  $("p").textContent = description;
}

const numbers = document.querySelectorAll("#summary b");
run.disabled = true;
// A card preview omits the brand field, so it skips the directory entirely.
query('{ related(sku: "retro") { sku name } }')
  .then(({ data }) => cards(data.related))
  .catch((error) => ($('[role="status"]').textContent = error.message))
  .finally(() => (run.disabled = false));

run.onclick = async () => {
  run.disabled = true;
  run.textContent = "Running…";
  numbers.forEach((number) => (number.textContent = "—"));
  try {
    const { data, extensions } = await query($(".recommendations code").textContent);
    const items = data.related;
    cards(items);
    $('[role="status"]').textContent = "Replaying GraphQL results";
    numbers[0].textContent = items.length;
    stage(1, "Four cards.", "Four fields.", "Each product resolves its own brand. The server collects the IDs before reading.");
    await wait();
    numbers[1].textContent = extensions.keys;
    stage(2, "Shared brands.", extensions.keys + " IDs.", "Runner and Drift share a brand. LoadMany sends its ID to the directory just once.");
    await wait();
    numbers[2].textContent = extensions.batches;
    stage(3, "One batch.", "Four results.", "The server matches brand names to the original cards in display order.");
    for (const [i, label] of document.querySelectorAll(".card span").entries()) {
      await new Promise((resolve) => setTimeout(resolve, 440));
      label.textContent = items[i].brand;
    }
    await wait();
    stage(4, "Four cards.", "One lookup.", "The next GraphQL request gets a new loader. Queries without brand skip the directory.");
    $('[role="status"]').textContent = "Replay complete";
  } catch (error) {
    $('[role="status"]').textContent = error.message;
  } finally {
    run.textContent = "Run again";
    run.disabled = false;
  }
};
