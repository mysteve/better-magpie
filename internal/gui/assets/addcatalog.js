// One form, whether opened on an assistant or the accounts page.
let sourceKind = "subscription";
window.resetCatalog = () => { sourceKind = "subscription"; };
window.catalogChoices = function (sheet, tiles, input, draw) {
  if (signing) sourceKind = "subscription";
  const options = [["subscription", t("Subscriptions")], ["key", t("API key")], ["local", t("On this machine")]];
  const bar = segs(options, sourceKind, (kind) => {
    sourceKind = kind;
    input.value = presetQuery = "";
    draw();
  });
  bar.classList.add("source-kind");
  sheet.insertBefore(bar, tiles);
};
function pickRow(ic, name, cls = "") {
  const b = el("button", "tile" + cls);
  b.dataset.pick = name; // the dialog it opens folds back into it, re-rendered
  const nm = el("span", "nm");
  nm.append(el("span", "n", name));
  b.append(icon(ic), nm);
  return b;
}

// morePluginsTile: the catalog's way to the Plugins tab, where more
// subscriptions are, each signed in to by a plugin
function morePluginsTile(q) {
  const b = el("button", "tile more-plugins");
  b.dataset.pick = "plugins";
  const nm = el("span", "nm");
  nm.append(el("span", "n", t("More in Plugins")));
  const ic = el("span", "puzzle");
  ic.append(svg(PUZZLE, 15, 1.4));
  b.append(ic, nm, svg(CHEV_R, 11, 1.6));
  b.title = t("Subscriptions magpie doesn't sign in to itself: install a plugin for one in the Plugins tab");
  b.onclick = () => openPlugins(q);
  return b;
}

// a row already added: a green dot after its name, and how many accounts
// when a subscription has more than one
function markAdded(b, n = 1) {
  b.classList.add("added");
  const nm = b.querySelector(".nm");
  nm.append(el("span", "have"));
  if (n > 1) nm.append(el("span", "cnt", String(n)));
}

// the catalog names a row without what its title tells: a subscription's
// plan in brackets, a preset's long name
const shortName = (name) => name.replace(/\s*[(（][^()（）]*[)）]\s*$/, "") || name;

// the first provider made from a preset, which may not have the preset's id
const presetProvider = (pr) => providers.providers.find((p) => p.preset === pr.id) || providers.providers.find((p) => p.id === pr.id);

// pairTile is a vendor's global and China presets as one row; the editor
// switches between them. A click adds the one not added yet, or opens the
// provider when both are.
function pairTile(pr, cn) {
  const both = [pr, cn];
  const b = pickRow(pr.icon || "generic", shortName(pr.short || pr.name), both.some((x) => editing?.preset === x.id) ? " on" : "");
  const added = both.filter((x) => x.added);
  b.title = both.map((x) => t(x === pr ? "Global" : "China") + " " + hostOf(x.chat || x.responses || x.anthropic) + (x.added ? " · " + t("Added") : "")).join("\n");
  if (added.length) markAdded(b);
  const next = both.find((x) => !x.added);
  b.onclick = () => reEdit(next ? { preset: next.id } : presetProvider(pr)?.id ?? pr.id);
  return b;
}

// subTile adds a subscription: one more account when the agent has some.
function subTile(x) {
  const have = providers.providers.find((p) => p.account?.agent === x.agent);
  const n = have ? (have.account.logins?.length || 1) : 0;
  const b = pickRow(x.icon, shortName(x.name), signing?.agent === x.agent ? " on" : "");
  b.title = t("{name} subscription", { name: x.name }) + " · " + x.plans;
  if (x.hint) b.title += "\n" + t(x.hint);
  // deprecated: badged (one with no account isn't offered here)
  if (!x.plugin && deprecatedSub(x.agent) && n) {
    b.querySelector(".nm").append(deprecatedBadge());
    b.title += "\n" + t("Deprecated") + " · " + t(DEPRECATED_WHY);
  }
  window.riskMark?.(b.querySelector(".nm"), x.agent);
  if (n) {
    markAdded(b, x.single ? 1 : n);
    b.title += "\n" + (x.single ? t("Signed in") : t(n === 1 ? "1 account" : "{n} accounts", { n })) + " · " + t(x.single ? "signed in · click to switch account" : "click to add another account");
  }
  b.onclick = (e) => signInFrom(e, scrollOnPurpose(e, 3000), x.agent, { where: 1 });
  return b;
}

function tile(pr) {
  const b = pickRow(pr.icon || "generic", pr.short || pr.name, editing?.preset === pr.id ? " on" : "");
  b.title = (pr.short ? pr.name + " · " : "") + (pr.note ? t(pr.note) : hostOf(pr.chat || pr.responses || pr.anthropic));
  if (pr.added) {
    markAdded(b);
    b.title = t("{name} is already added — open it", { name: pr.name });
    const have = presetProvider(pr);
    b.onclick = () => reEdit(have?.id ?? pr.id);
  } else {
    b.onclick = () => reEdit({ preset: pr.id });
  }
  return b;
}

// Searching covers all sources, including those on other tabs.
window.drawCatalog = function (tiles, query) {
  tiles.replaceChildren();
  const f = query.trim().toLowerCase();
  // the note is found in the words it is shown in, too (远程 for Remote magpie)
  const hit = (pr) => !f || pr.name.toLowerCase().includes(f) || pr.id.includes(f) || hostOf(pr.chat || pr.responses || pr.anthropic).includes(f) || (pr.note || "").toLowerCase().includes(f) || (pr.note ? t(pr.note).toLowerCase().includes(f) : false);
  // a section: its name, what it is in a word, and its rows, three to a line
  const section = (title, hint) => {
    const k = el("div", "kind");
    k.append(el("b", "", t(title)));
    if (hint) k.append(el("span", "", t(hint)));
    const grid = el("div", "grid");
    // what the rows say is magpie's or a vendor's, the same for everyone, so
    // Hide accounts leaves it: a plan of Google's is called Standard, and so
    // may a provider of the user's be. A sign-in under way, with its account,
    // stands under the grid
    grid.dataset.noPii = "";
    tiles.append(k, grid);
    return grid;
  };
  // the sign-in under way, under its section's tiles. Under the list, one
  // an open editor started is that editor's
  const signIn = (xs) => {
    const w = xs.find((x) => signing?.agent === x.agent);
    if (w) tiles.append(renderSigning(w));
  };
  let any = false;
  // one moved onto its plugin stays where it was, signing in through it;
  // a deprecated one whose plugin is installed is that plugin's row alone
  // (ARNO on Discord: Qoder CN twice), and one with no account isn't
  const named = (x) => !f || x.name.toLowerCase().includes(f) || x.agent.includes(f) || "subscription".includes(f);
  const subs = SUBS.filter((x) => !(replacedSub(x.agent) || unusedSub(x.agent)) || signing?.agent === x.agent).map((x) => subOf(x.agent)).filter(named);
  const inPlugins = f && SUBS.some((x) => unusedSub(x.agent) && signing?.agent !== x.agent && named(subOf(x.agent)));
  // partners pay to be listed first, under a heading that says so; who
  // they are comes from usemagpie.ai (internal/provider/partners.go), and
  // each may name the languages it is shown in
  // under the list, what comes after the partners folds away (foldBelow)
  if (f || sourceKind === "subscription") {
    if (subs.length || inPlugins) {
      any = true;
      const grid = section("Subscriptions", "sign in, no key");
      for (const x of subs) grid.append(subTile(x));
      if (!f || inPlugins) grid.append(morePluginsTile(f));
      signIn(subs);
    }
    const plugged = pluginSubs().filter((x) => !(movedSub(x.agent) && SUBS.some((y) => y.agent === x.agent))).filter((x) => !f || x.name.toLowerCase().includes(f) || x.agent.includes(f) || "plugin".includes(f));
    if (plugged.length) {
      any = true;
      const grid = section("From plugins", "signed in by an OpenCode plugin or a pi package");
      for (const x of plugged) grid.append(subTile(x));
      signIn(plugged);
    }
    // the removed ones the user asked not to be reminded of, each with its
    // two ways out side by side: added back as it was, or signed out for
    // good (#694, mintonight: no menu to open first, and no "Don't show
    // here": hiding one left its sign-in where it was). One hidden before
    // (#116) is listed with the rest.
    const gone = (providers.excluded || []).filter((x) => x.quiet && x.provider && (!f || x.agentName.toLowerCase().includes(f) || x.agent.includes(f)));
    if (gone.length) {
      any = true;
      const grid = section("Removed from magpie", "still signed in");
      for (const x of gone) {
        const r = el("div", "tile removed");
        r.dataset.pick = "removed:" + x.provider; // not the subscription's own row, named alike
        const nm = el("span", "nm");
        nm.append(el("span", "n", x.agentName));
        const back = el("button", "text action", t("Add it back"));
        back.title = t("its accounts and model picks as they were");
        back.onclick = (e) => { e.stopPropagation(); providerAction("show", { id: x.provider }, t("{name} added back", { name: x.agentName })); };
        const out = el("button", "text action danger", t("Sign out…"));
        out.title = t("magpie forgets its accounts; adding it again signs in afresh");
        out.onclick = (e) => { e.stopPropagation(); forgetAsk("askForgetAccount", x); };
        const acts = el("span", "acts");
        acts.append(back, out);
        r.append(icon(x.agentIcon), nm, acts);
        grid.append(r);
      }
    }
  }
  // another computer's magpie is no relay: a heading of its own, after
  // this machine's (Avalon on Discord didn't find it among the relays)
  for (const [kind, title, hint] of [["vendor", "Vendors", "the makers' own APIs"], ["relay", "Relays", "one key, many vendors"], ["local", "On this machine", ""], ["remote", "Another computer's magpie", "shared on its network"]]) {
    // a vendor's China endpoint is a preset of its own: one row with the global one
    if (!f && sourceKind !== (kind === "local" ? "local" : "key")) continue;
    const rows = providers.presets.filter((p) => p.kind === kind && !globalOf(p))
      .map((p) => [p, chinaOf(p)]).filter(([p, cn]) => hit(p) || (cn && hit(cn)));
    if (!rows.length) continue;
    any = true;
    const grid = section(title, hint);
    for (const [pr, cn] of rows) grid.append(cn ? pairTile(pr, cn) : tile(pr));
  }
  if (!any && !f) {
    tiles.append(el("div", "none", t("No matching providers")));
  } else if (!any) {
    const none = el("div", "none");
    none.append(t("Nothing called “{q}”. ", { q: query.trim() }));
    const b = el("button", "link", t("Add it as a custom provider"));
    b.onclick = () => reEdit({ custom: true });
    const pl = el("button", "link", t("look for a plugin"));
    pl.onclick = () => openPlugins(query.trim());
    none.append(b, t(", or "), pl);
    tiles.append(none);
  }
  return any;
};

// catalogTools: a provider that is in no catalog, by its address, and the
// ones other apps have
window.catalogTools = function () {
  const c = el("button", "text custom" + (editing?.custom ? " on" : ""));
  c.append(svg(PLUS, 11, 1.8), t("Custom provider"));
  c.dataset.pick = "custom";
  c.title = t("any OpenAI or Anthropic compatible URL");
  c.onclick = () => reEdit({ custom: true });
  const imp = el("button", "text", t("Import…"));
  imp.dataset.pick = "import";
  imp.title = t("Bring over providers set up in other apps");
  imp.onclick = openImportApps;
  return [c, imp];
};
