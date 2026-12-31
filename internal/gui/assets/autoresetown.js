import "./acctfind.js";

window.autoResetOwnPaint = function (s) {
  const head = $("#codexAutoResetRow");
  const list = head.parentElement;
  list.querySelectorAll(".ar-own, .acct-fold").forEach((r) => r.remove());
  const on = s.codexAutoReset || [];
  // the accounts there are, not the ones a switch was saved for: an
  // account removed before its switch went with it (provider's
  // forgetCodexAccountSettings) stayed listed for good (visamzh on X)
  const users = [...(s.codexUsers || [])];
  head.hidden = !users.length;
  // each account's resets, read as the providers' editor reads them,
  // with Use beside them (husky_bobo on X looked for it here)
  const held = users.length ? loginUsageOf("codex") : null;
  if (users.some((user) => !Object.keys(held || {}).some((u) => u.toLowerCase() === user.toLowerCase()))) loginUsage.codex?.loading?.then(() => { if (!head.hidden && loginUsage.codex?.data) autoResetOwnPaint(prefs || s); });
  let after = head;
  for (const user of users) {
    const r = el("div", "row pref ar-own");
    r.dataset.user = user;
    const who = el("div", "who");
    const shown = shownOf(provOfAgent("codex"), user), name = shownEl("div", "name", shown);
    name.title = user;
    who.append(name);
    const q = held && Object.entries(held).find(([u]) => u.toLowerCase() === user.toLowerCase())?.[1];
    if (q?.resets?.count && !q.error && !q.resets.byWindow) {
      const qu = { ...q, provider: "codex", user };
      const sub = el("div", "sub ar-own-resets");
      const use = el("button", "text", t("Use a reset"));
      use.title = resetUseTitle(qu);
      use.setAttribute("aria-haspopup", "dialog");
      use.onclick = (e) => { e.stopPropagation(); askReset(qu); };
      sub.append(resetsWords(qu.resets, qu), " ", use);
      who.append(sub);
    }
    // The weekly policy is independent for each account.
    const was = on.includes(user.toLowerCase()) ? autoResetWhenOf(s.codexAutoResetOnly?.[user.toLowerCase()]) : { week: false };
    const cases = el("div", "ar-own-cases");
    for (const c of AUTO_RESET_CASES) {
      const line = el("div", "ar-own-case");
      line.dataset.case = c.id;
      const say = el("span", "ar-own-say", t(c.say));
      say.title = t(was[c.id] ? c.on : c.off);
      const pick = segs([["off", t("Off")], ["on", t("On")]], was[c.id] ? "on" : "off", async (v) => {
        try {
          prefs = await writingPrefs(api("settings/codex-auto-reset", { user, on: v === "on", when: c.id }));
          if (state) state.settings = prefs;
          const now = (prefs.codexAutoReset || []).includes(user.toLowerCase()) ? autoResetWhenOf(prefs.codexAutoResetOnly?.[user.toLowerCase()]) : { week: false };
          status(autoResetStatus(shown.text, now), "ok");
          renderSettings();
          if (quotas) renderQuotas(); // the account's card says the same
        } catch (e) {
          statusTErr(e);
          renderSettings();
        }
      });
      pick.setAttribute("aria-label", t("Auto-use resets") + " · " + t(c.say) + " · " + shown.text);
      line.append(say, pick);
      cases.append(line);
    }
    r.append(who, cases);
    after.after(r);
    after = r;
  }
  acctFoldRows([...list.querySelectorAll(".ar-own")], "codexReset");
  renderResetDays(s, head.hidden);
  renderResetWait(s, head.hidden);
};

// renderResetWait: how near its renewal a used-up week is waited for
// instead of using a reset (settings/codex-reset-wait; Steve055s on X),
// for every account; Off, the default, never waits. A pick from the app's
// menu; a value set outside the choices (the CLI) is shown and kept.
const RESET_WAITS = [0, 3, 6, 12, 24, 48, 72];
function renderResetWait(s, hidden) {
  const row = $("#codexResetWaitRow");
  if (!row) return;
  row.hidden = hidden;
  const cur = s.codexResetWait || 0;
  const waits = RESET_WAITS.includes(cur) ? RESET_WAITS : [...RESET_WAITS, cur].sort((a, b) => a - b);
  const name = (h) => h ? t("Within {lead}", { lead: resetLeadWords(h * 60) }) : t("Off");
  const b = el("button", "sess-pick reset-wait");
  b.type = "button";
  b.setAttribute("aria-haspopup", "menu");
  b.setAttribute("aria-label", t("Wait for a week about to renew") + ": " + name(cur));
  // every choice in one cell, the current one seen, as the lead's button
  const say = el("span", "rl-say");
  for (const h of waits) {
    const w = el("span", h === cur ? "on" : "", name(h));
    if (h !== cur) w.setAttribute("aria-hidden", "true");
    say.append(w);
  }
  b.append(say, svg(CHEV, 11, 1.6));
  b.onclick = (e) => {
    e.stopPropagation();
    if (b.classList.contains("open")) return closeProtoMenu();
    const opts = waits.map((h) => ({ v: String(h), name: name(h), note: h ? "" : "Default", literalName: true }));
    openProtoMenu(b, opts, String(cur), (v) => set(Number(v)), "Wait for a week about to renew", "sess-menu", "right");
  };
  const set = async (h) => {
    if (h === cur) return renderSettings();
    try {
      prefs = await writingPrefs(api("settings/codex-reset-wait", { hours: h }));
      if (state) state.settings = prefs;
      renderSettings();
      if (quotas) renderQuotas(); // the cards' words say it too
    } catch (err) {
      statusTErr(err);
      renderSettings();
    }
  };
  $("#codexResetWaitPick").replaceChildren(b);
}

// renderResetDays: the days a reset may have left before it expires to be
// used by itself, from and to, for every account (settings/codex-reset-days;
// shangyuan0818 on X). Empty is no bound; both empty, every one, the
// default. Enter or leaving the two saves, Escape puts a field back.
const RESET_DAYS_MOST = 365;
// RESET_LEADS: the lead's choices in minutes, 3 to 1440 as the gateway takes it
function renderResetDays(s, hidden) {
  const row = $("#codexResetDaysRow");
  if (!row) return;
  row.hidden = hidden;
  const pick = $("#codexResetDaysPick");
  // a redraw leaves a field being typed in
  if (pick.contains(document.activeElement)) return;
  const was = [s.codexResetDaysLeast || 0, s.codexResetDaysMost || 0];
  const box = el("div", "reset-days");
  const fields = ["At least", "At most"].map((name, n) => {
    const i = input(was[n] ? String(was[n]) : "", n ? "∞" : "0");
    i.className = "words compact-num";
    i.inputMode = "numeric";
    i.setAttribute("aria-label", t(name) + " · " + t("days left"));
    i.onkeydown = (e) => {
      e.stopPropagation();
      if (e.key === "Escape") i.value = was[n] ? String(was[n]) : "";
      if (e.key === "Enter" || e.key === "Escape") i.blur();
    };
    // saved as the pair is left, not as the first is: from 3–7 to 10–20
    // is never 10–7 on the way
    i.onblur = () => setTimeout(() => box.contains(document.activeElement) || save());
    return i;
  });
  box.append(fields[0], el("span", "", "–"), fields[1], el("span", "", t("days left")));
  pick.replaceChildren(box);
  async function save() {
    const [least, most] = fields.map((i) => i.value.trim()).map((v) => (/^\d+$/.test(v) ? Number(v) : v ? NaN : 0));
    if (!(least <= RESET_DAYS_MOST && most <= RESET_DAYS_MOST) || most && least > most) {
      status(t("Days are whole numbers from 0 to 365, the first no more than the second"), "err");
      return renderSettings();
    }
    if (least === was[0] && most === was[1]) return;
    try {
      prefs = await writingPrefs(api("settings/codex-reset-days", { least, most }));
      if (state) state.settings = prefs;
      renderSettings();
      if (quotas) renderQuotas(); // the cards' words say it too
    } catch (err) {
      statusTErr(err);
      renderSettings();
    }
  }
}
