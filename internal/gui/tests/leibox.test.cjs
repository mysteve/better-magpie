// Use the packaged module, including its real Canvas renderers.
const { test } = require("node:test");
const assert = require("node:assert/strict");
const { chromium, webkit } = require("playwright");
const { server } = require("./app-pages.cjs");

for (const engine of process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"]) {
  test(engine + ": LeiBox lifecycle", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    const home = "http://magpie.test/?view=agents";
    const empty = { agents: [], profiles: [], settings: { lang: "zh", theme: "light" } };

    async function open(t, width, state = empty) {
      const page = await browser.newPage({ viewport: { width, height: 740 }, reducedMotion: "no-preference" });
      const errors = [], loads = [];
      page.setDefaultTimeout(8000);
      page.setDefaultNavigationTimeout(60000);
      page.on("pageerror", (e) => errors.push(e.message));
      page.on("request", (r) => {
        if (r.url().endsWith("/vendor/leibox/scenes.js")) loads.push(r.url());
      });
      t.after(async () => {
        await page.close();
        assert.deepEqual(errors, []);
      });
      await page.route("**/*", server("zh"));
      if (state) await page.route("**/api/state", (r) => r.fulfill({ json: state }));
      return { page, loads };
    }

    await t.test("no decorative module on a configured machine", async (t) => {
      const { page, loads } = await open(t, 1100, null);
      await page.goto(home);
      await page.locator("#agents .row.agent").first().waitFor();
      assert.deepEqual(loads, []);
      assert.equal(await page.locator("#agentsLead button > svg").count(), 3);
    });

    for (const width of [1100, 408]) await t.test("rescan and cleanup at " + width, async (t) => {
      const { page, loads } = await open(t, width);
      let done;
      const pending = new Promise((resolve) => { done = resolve; });
      const rescans = [];
      await page.route("**/api/agents/rescan", async (r) => {
        rescans.push(r.request().method());
        await pending;
        await r.fulfill({ json: { ...empty, agents: [{ id: "codex", name: "Codex", fields: [] }] } });
      });
      await page.goto(home);
      const art = page.locator("#agents .lb-scene canvas");
      await art.nth(2).waitFor();
      assert.equal(await art.count(), 3);
      assert.equal(await page.evaluate(() => {
        const view = document.querySelector("#view-agents");
        return view.scrollWidth > view.clientWidth;
      }), false);
      await page.locator("#nav button[data-view=providers]").click();
      await art.first().waitFor({ state: "detached" });
      await page.locator("#nav button[data-view=agents]").click();
      await art.nth(2).waitFor();
      assert.equal(loads.length, 1);
      const check = page.locator(".lb-check");
      await check.click();
      const orb = page.locator("#sync .lb-orb canvas");
      await orb.waitFor({ state: "attached" });
      await check.click();
      assert.deepEqual(rescans, ["POST"]);
      assert.equal(await check.getAttribute("aria-busy"), "true");
      await page.evaluate(() => document.documentElement.dataset.motion = "reduce");
      await orb.waitFor({ state: "detached" });
      done();
      await page.locator("#agents .row.agent").waitFor();
      await page.locator('#sync[aria-busy="false"]').waitFor({ state: "attached" });
      assert.equal(await art.count(), 0);
      assert.equal(await check.count(), 0);
    });

    await t.test("rendering failure still leaves a usable refresh button", async (t) => {
      const { page } = await open(t, 410);
      await page.route("**/vendor/leibox/scenes.js", (r) => r.abort());
      await page.route("**/api/agents/rescan", (r) => r.fulfill({ json: empty }));
      await page.goto(home);
      await page.locator(".lb-scene[hidden]").waitFor({ state: "attached" });
      const post = page.waitForRequest("**/api/agents/rescan");
      await page.locator(".lb-check").click();
      assert.equal((await post).method(), "POST");
    });
  });
}
