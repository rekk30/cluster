document.addEventListener("click", (event) => {
  const row = event.target.closest(".widget-type-bookmarks li > .flex");
  const link = row?.querySelector(".bookmarks-link");

  if (!link || event.target.closest("a") || event.button !== 0) return;

  if (event.metaKey || event.ctrlKey || event.shiftKey) {
    window.open(link.href, "_blank", "noopener,noreferrer");
    return;
  }

  window.location.assign(link.href);
});

document.addEventListener("auxclick", (event) => {
  if (event.button !== 1) return;

  const row = event.target.closest(".widget-type-bookmarks li > .flex");
  const link = row?.querySelector(".bookmarks-link");

  if (!link) return;

  event.preventDefault();
  window.open(link.href, "_blank", "noopener,noreferrer");
});
