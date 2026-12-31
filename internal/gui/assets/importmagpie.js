// The preview is read-only. Only a confirmation sends the empty import
// request. The source, credentials and duplicate decisions stay on the server.
function providerItem(item) {
  const row = el("li", "mi-row");
  const info = el("div");
  info.append(el("strong", "", item.name || item.id));
  const endpoint = [item.preset, item.baseUrl].filter(Boolean).join(" · ");
  if (endpoint) info.append(el("small", "", endpoint));
  const meta = el("div", "mi-meta");
  const key = item.keyMasked || "";
  meta.append(el("code", "", !key ? t("No key") : /…|••|\*\*|\.\.\./.test(key) ? key : "••••"),
    el("span", "", t(item.modelsCount === 1 ? "{n} model" : "{n} models", { n: item.modelsCount })));
  info.append(meta);
  const label = item.status === "duplicate" ? "Already exists, will skip"
    : item.status === "conflict" ? "Will save under a new name" : "Ready to import";
  const badge = el("span", "mi-badge", t(label));
  badge.dataset.status = item.status;
  row.append(info, badge);
  return row;
}

export function preview() {
  if (view !== "providers" || document.querySelector("dialog[open]")) return;
  const dialog = el("dialog", "ws-dialog mi-dialog");
  const shell = el("div", "ws-shell");
  const title = el("h2", "", t("Import providers from Magpie"));
  title.id = "mi-title";
  dialog.setAttribute("aria-labelledby", title.id);
  const body = el("div", "ws-content");
  const message = el("p", "mi-message");
  message.setAttribute("role", "status");
  const footer = el("footer");
  const cancel = el("button", "ws-btn", t("Cancel"));
  const submit = el("button", "ws-btn ws-primary tactile-push-button");
  footer.append(cancel, submit);
  shell.append(title, message, body, footer);
  dialog.append(shell);
  document.body.append(dialog);
  cancel.onclick = () => dialog.close();
  dialog.oncancel = e => { if (cancel.disabled) e.preventDefault(); };
  dialog.onclose = () => dialog.remove();

  function notice(text, retry) {
    message.textContent = text;
    message.classList.toggle("mi-error", !!retry);
    cancel.disabled = false;
    cancel.textContent = t("Close");
    submit.hidden = !retry;
    submit.disabled = false;
    submit.textContent = t("Try again");
    submit.onclick = retry || null;
  }
  function failed(error, fallback) {
    notice(error.status === 404 ? t("This service does not support Magpie import yet.") : t(fallback), read);
  }
  async function read() {
    body.replaceChildren();
    notice(t("Reading Magpie configuration…"));
    try {
      const data = await api("import-magpie/preview");
      if (!dialog.open) return;
      if (data?.found === false) return notice(t("No local Magpie configuration folder found."));
      if (!data?.found || !Array.isArray(data.items) || !Number.isInteger(data.importable)) throw new Error();
      const source = el("div", "mi-source");
      source.append(el("small", "", t("Source folder · The original configuration stays unchanged")), el("code", "", data.sourceDir));
      body.append(source);
      if (!data.items.length) return notice(t("No providers in this folder."));
      const list = el("ul", "mi-list");
      list.append(...data.items.map(providerItem));
      body.append(list);
      if (!data.importable) return notice(t("All providers are already synced."));
      message.textContent = "";
      cancel.textContent = t("Cancel");
      submit.textContent = t("Import all ({n})", { n: data.importable });
      submit.hidden = false;
      submit.onclick = save;
    } catch (e) { failed(e, "Could not read the preview. Check the connection and try again."); }
  }
  function busy() {
    cancel.disabled = submit.disabled = true;
    submit.textContent = t("Importing providers…");
  }
  async function save() {
    busy();
    const before = pvIds();
    let result;
    try {
      result = await api("import-magpie", {});
      if (!Number.isInteger(result?.imported) || !Number.isInteger(result.skipped)) throw new Error();
    } catch (e) { return failed(e, "Could not confirm the import. Check the preview again."); }
    // A failed read after a successful write retries the read alone.
    async function refresh() {
      busy();
      try {
        await loadProviders.first;
        adding = false;
        await loadProviders();
      } catch {
        return notice(t("Import complete. Retry loading the list."), refresh);
      }
      dialog.close();
      pvMarkAdded(before);
      window.agentsStale();
      status(t("Imported {n} providers from Magpie, skipped {skipped} duplicates.", {
        n: result.imported, skipped: result.skipped,
      }), "ok", 5000);
    }
    await refresh();
  }
  dialog.showModal();
  read();
}
