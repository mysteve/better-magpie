// Run with Node's test runner and Playwright on the module path; see README.md.
// Exercise visible entry points, with existing preferences and no real writes.
const { test } = require("node:test");
const assert = require("node:assert/strict");
const { chromium, webkit } = require("playwright");
const { server } = require("./app-pages.cjs");

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": assistant workflows", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    async function fixture(t, width = 1130) {
      const p = await browser.newPage({ viewport: { width, height: 780 }, reducedMotion: "reduce" });
      p.setDefaultTimeout(5000);
      p.setDefaultNavigationTimeout(60000);
      const errors = [], reads = [];
      p.on("pageerror", (e) => errors.push(e.message));
      p.on("request", (r) => { if (r.url().includes("/api/")) reads.push(new URL(r.url())); });
      t.after(async () => {
        await p.close();
        assert.deepEqual(errors, []);
      });
      await p.route("**/*", server("zh", { folds: true, newSkill: true }));
      return { p, reads };
    }
    const home = "http://magpie.test/?view=agents";
    const nav = "#nav > button[data-view]:not([hidden])";
    const goto = (p, view) => p.locator("#nav > button[data-view=" + view + "]").click();
    const open = async (p, id) => p.locator("#view-" + id + ":not([hidden])").waitFor();

    for (const width of [1130, 408]) await t.test("first launch and returning to models at " + width, async (t) => {
      const { p, reads } = await fixture(t, width);
      await p.route("**/boot.js", (r) => r.fulfill({ contentType: "text/javascript",
        body: 'window.bootPrefs = {lang:"zh",web:false,useForAsk:true,useForHidden:["library","usage"]};' }));
      await p.goto(home);
      await p.locator("#agentsLead .primary").waitFor();
      assert.deepEqual(await p.locator(nav).evaluateAll((bs) => bs.map((b) => b.dataset.view)),
        ["today", "tasks", "projects", "delivery", "records", "agents", "providers", "usage", "library"]);
      assert.ok(await p.locator(nav).evaluateAll((bs) => bs.every((b) => {
        const r = b.getBoundingClientRect();
        return r.width > 0 && r.left >= 0 && r.right <= innerWidth;
      })));
      assert.equal(await p.locator(".profile-more").getAttribute("open"), null);
      assert.equal(await p.locator("#agentsUpdates, #useForRow").count(), 0);
      await p.locator("#agentsLead .primary").click();
      await open(p, "providers");
      const kinds = p.locator("#addSheet .source-kind [data-seg]");
      await kinds.first().waitFor();
      assert.deepEqual(await kinds.allTextContents(), ["订阅", "API 密钥", "本机"]);
      await kinds.nth(2).click();
      assert.equal(await kinds.nth(2).getAttribute("aria-pressed"), "true");
      await p.locator("#modelTools [data-task-page=groups]").click();
      await open(p, "groups");
      await p.locator(".rt-global-settings > summary").click();
      await p.locator(".rt-global-settings .rt-gset").first().waitFor();
      await p.locator("#view-groups .rt-gnew").click();
      const advanced = p.locator(".rt-gedit details.rt-gadv");
      await advanced.waitFor();
      assert.equal(await advanced.getAttribute("open"), null);
      await advanced.locator("summary").first().click();
      await advanced.locator("[data-seg=order].on").first().waitFor();
      await p.locator(".rt-gedit").getByRole("button", { name: "取消", exact: true }).last().click();
      await p.locator("#navBack").click();
      await open(p, "providers");
      assert.ok(!reads.some((u) => u.pathname.includes("/usefor")));
    });

    await t.test("import menu, installed resources and extensions", async (t) => {
      const { p } = await fixture(t);
      await p.goto(home);
      await goto(p, "library");
      await p.locator(".task-extensions").waitFor();
      assert.equal(await p.locator("#view-library .lib-tabs .opt").count(), 3);
      await p.locator(".task-extensions").click();
      await p.locator(".proto-menu .pm-item").first().click();
      await p.locator(".lib-tabs .opt.on").filter({ hasText: "记忆" }).waitFor({ state: "attached" });
      await goto(p, "agents");
      await p.locator("#agentsLead [data-feature=library]").click();
      await p.locator(".proto-menu .pm-item").filter({ hasText: "技能" }).click();
      await p.locator('.lib-skillparts [data-seg=discover].on').waitFor();
      await p.locator("#navBack").click();
      await open(p, "agents");
    });

    await t.test("request details reuse one local trace and omit raw account data", async (t) => {
      const { p, reads } = await fixture(t);
      // The packaged window wraps show() to load secondary views on demand.
      const fs = require("node:fs/promises"), path = require("node:path");
      const html = await fs.readFile(path.join(__dirname, "../assets/index.html"), "utf8");
      const scripts = ["plugins/library/client.js", "plugins/routing/client.js"];
      let late = html;
      for (const file of scripts) late = late.replace('<script src="' + file + '">', '<script type="late" src="' + file + '">');
      late = late.replace('src="plugins/routing/client.js"></script>', (tag) =>
        tag + '<script src="lateparts.js"></script><script src="windowparts.js"></script>');
      await p.route(home, (r) => r.fulfill({ contentType: "text/html", body: late }));
      await p.route("**/api/gateway/route?*", (r) => r.fulfill({ json: {
        order: [{ id: "raw-a", name: "First" }, { id: "raw-b", name: "Second" }],
        tries: [{ id: "raw-a", model: "m-1", ms: 700, fail: "quota", status: 429, error: "private-text" },
          { id: "raw-b", model: "m-2", ms: 1020, status: 200 }],
      } }));
      await p.goto(home);
      await p.locator("#agentsLead [data-requests]").click();
      await p.locator(".led-row").first().waitFor();
      assert.ok(!reads.some((u) => u.pathname === "/api/usage"), "unnecessary overview request");
      const reading = p.waitForRequest((r) => {
        const u = new URL(r.url());
        return u.pathname === "/api/usage/requests" && u.searchParams.get("period")?.includes("..");
      });
      await p.locator("#period .opt", { hasText: "本周" }).click();
      const span = new URL((await reading).url()).searchParams.get("period").split("..");
      assert.equal(new Date(span[0] + "T12:00:00").getDay(), 1);
      assert.equal(span[1], await p.evaluate(() => new Date().toLocaleDateString("sv-SE")));
      await p.locator(".led-row").first().click();
      await p.locator(".led-route-history summary").click();
      const list = p.locator(".led-route-history li");
      await list.first().waitFor();
      const attempts = await list.allTextContents();
      assert.match(attempts[0], /First.*m-1.*429.*额度/);
      assert.match(attempts[1], /Second.*m-2.*200/);
      assert.doesNotMatch(attempts.join(" "), /raw-|private-text/);
      assert.equal(reads.filter((u) => u.pathname === "/api/gateway/route").length, 1);
    });

    await t.test("multiple accounts expand on request and preserve the choice", async (t) => {
      const { p } = await fixture(t);
      await p.goto(home);
      await goto(p, "usage");
      const card = p.locator('#subscriptionUsage .subscription-card[data-provider="codex"]');
      const more = card.locator(".subscription-head .quota-more");
      await more.waitFor();
      assert.equal(await more.getAttribute("aria-expanded"), "false");
      assert.equal(await card.locator(".quota-autoreset:visible").count(), 0);
      await more.click();
      await card.locator(".quota-autoreset").first().waitFor();
      await p.reload();
      await more.waitFor();
      assert.equal(await more.getAttribute("aria-expanded"), "true");
    });

    await t.test("installed plugins need no market, discovery lists providers", async (t) => {
      const { p, reads } = await fixture(t);
      await p.goto(home);
      await p.locator("#prefs").click();
      await p.locator("#setPage-general [data-task-page=plugins]").click();
      await open(p, "plugins");
      await p.locator("#view-plugins").getByText("已安装", { exact: false }).first().waitFor({ state: "attached" });
      assert.ok(!reads.some((u) => /^\/api\/plugins\/(listings|market|npm)$/.test(u.pathname)));
      await goto(p, "providers");
      await p.locator("#modelTools [data-task-page=plugins]").click();
      await p.locator('.pm-card[data-pkg$="river-auth"]').first().waitFor();
      assert.equal(await p.locator('.pm-card[data-pkg$="agent-kilo"]:visible').count(), 0);
    });

    await t.test("attach only the selected assistant after choosing a model", async (t) => {
      const { p } = await fixture(t);
      const assistant = { id: "claude", name: "Claude Code", icon: "claudecode-color" };
      const models = ["one", "two", "three"];
      const account = {
        id: "alpha", name: "Alpha", icon: "openai", host: "alpha.example",
        models: models.map((id) => ({ id, on: true })), key: { set: true, masked: "sk-xxx" }, agents: [assistant],
      };
      const field = {
        key: "model", label: "model", value: "default",
        options: [{ value: "default", label: "Default", reset: true },
          ...models.map((id) => ({ ref: "alpha/" + id, value: "magpie/alpha/" + id, label: id, group: "Alpha" }))],
      };
      const state = { agents: [{ ...assistant, fields: [field] }], profiles: [], settings: { lang: "zh", theme: "light" } };
      const writes = [];
      await p.route("**/api/state", (r) => r.fulfill({ json: state }));
      await p.route("**/api/providers", (r) => r.fulfill({ json: {
        providers: [account], presets: [], excluded: [], gateway: { running: true, window: true }, plugins: [],
      } }));
      await p.route("**/api/set", (r) => {
        const request = r.request().postDataJSON();
        writes.push(request);
        field.value = request.value;
        return r.fulfill({ json: state });
      });
      await p.addInitScript(() => {
        localStorage.setItem("magpie.modelFavorites", JSON.stringify(["alpha/three"]));
        localStorage.setItem("magpie.recentModels", JSON.stringify({ claude: ["alpha/one"] }));
      });
      await p.goto(home);
      await goto(p, "providers");
      await p.locator(".link-agent").click();
      await p.locator(".proto-menu .pm-item").filter({ hasText: "Claude Code" }).click();
      const pop = p.locator("#pop");
      await pop.getByText("two", { exact: true }).waitFor();
      assert.equal(field.value, "default");
      assert.match(await pop.innerText(), /three[\s\S]*one[\s\S]*two/);
      await pop.getByText("two", { exact: true }).click();
      await p.waitForFunction(() => JSON.parse(localStorage.getItem("magpie.recentModels")).claude[0] === "alpha/two");
      assert.deepEqual(writes, [{ agent: "claude", field: "model", value: "magpie/alpha/two" }]);
    });
  });
}
