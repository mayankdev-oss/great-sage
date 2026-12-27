const choices = Array.from(document.querySelectorAll(".choices a"));
const preview = document.querySelector(".preview");
const photo = preview.querySelector("img");
const caption = document.querySelector("#caption");
const descriptions = [
  caption.textContent,
  "Zoom in, pan and check the full frame before adding a photo to your show.",
  "Preview the order, remove a photo or set a pace of 2 to 30 seconds per slide.",
  "Open a vault with your passphrase or use your recovery key to reset it.",
  "Choose a backup snapshot and restore your photos into an empty folder.",
];
let current = 0;
function show(index) {
  current = (index + choices.length) % choices.length;
  const selected = choices[current];
  choices.forEach((link) => {
    if (link === selected) link.setAttribute("aria-current", "true");
    else link.removeAttribute("aria-current");
  });
  preview.href = selected.href;
  photo.src = selected.href;
  photo.alt = "Family Vault " + selected.textContent + " screen";
  caption.textContent = descriptions[current];
}
choices.forEach((link, index) => {
  link.addEventListener("click", (event) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
      return;
    event.preventDefault();
    show(index);
  });
});
document.querySelectorAll(".stage button").forEach((button, index) => {
  button.hidden = false;
  button.addEventListener("click", () => show(current + (index ? 1 : -1)));
});
