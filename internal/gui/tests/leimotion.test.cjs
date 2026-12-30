// Hold the animation clocks to interrupt them deterministically.
const { test } = require("node:test");
const assert = require("node:assert/strict");
const { chromium, webkit } = require("playwright");
const { server } = require("./app-pages.cjs");

for (const engine of (process.env.BROWSER ? [process.env.BROWSER] : ["chromium", "webkit"])) {
  test(engine + ": window transitions", async (t) => {
    const browser = await (engine === "webkit" ? webkit.launch() : chromium.launch({ channel: "chromium" }));
    t.after(() => browser.close());
    async function open(t, width = 1120, search = "?view=agents", setup) {
      const page = await browser.newPage({ viewport: { width, height: 760 }, reducedMotion: "no-preference" });
      page.setDefaultTimeout(5000);
      page.setDefaultNavigationTimeout(60000);
      const errors = [];
      page.on("pageerror", (e) => errors.push(e.message));
      if (setup) await page.addInitScript(setup);
      await page.route("**/*", server("zh"));
      await page.goto("http://magpie.test/" + search);
      await page.locator("#agents .agent").first().waitFor({ state: "attached" });
      t.after(async () => { await page.close(); assert.deepEqual(errors, []); });
      return page;
    }

    await t.test("fast switches replace the previous animation, refresh does not restart it", async (t) => {
      const page = await open(t);
      const result = await page.evaluate(async () => {
        const active = () => document.querySelector("main:not([hidden])").getAnimations().find((a) => a.id === "lei-page");
        await window.show("providers");
        const first = active();
        if (!first) return "missing page transition";
        first.pause();
        await window.show("providers");
        const same = active() === first;
        await window.show("library");
        const next = active();
        next.pause();
        const pinned = next.effect.getKeyframes().every((k) => !k.transform || k.transform === "none");
        await window.show("usage");
        const visible = [...document.querySelectorAll("main:not([hidden])")].map((e) => e.id);
        return { same, pinned, visible, replaced: first.playState === "idle" && next.playState === "idle", playing: !!active() };
      });
      assert.deepEqual(result, { same: true, pinned: true, visible: ["view-usage"], replaced: true, playing: true });
    });

    await t.test("enter and back use opposite directions in a compact window", async (t) => {
      const page = await open(t, 480);
      await page.waitForFunction(() => typeof document.querySelector("#navBack").onclick === "function");
      const result = await page.evaluate(async () => {
        const start = () => document.querySelector("main:not([hidden])").getAnimations().find((a) => a.id === "lei-page")?.effect.getKeyframes()[0].transform;
        document.querySelector("#agentsLead [data-requests]").click();
        await Promise.resolve();
        const into = start();
        await document.querySelector("#navBack").onclick();
        return [into, start(), document.querySelector("main:not([hidden])").id];
      });
      assert.match(result[0], /translateX\([1-9]/);
      assert.match(result[1], /translateX\(-[1-9]/);
      assert.equal(result[2], "view-agents");
    });

    await t.test("reversing a disclosure starts at its current height and restores native layout", async (t) => {
      const page = await open(t);
      const result = await page.evaluate(async () => {
        const d = document.querySelector("details.profile-more"), s = d.querySelector("summary");
        const move = () => d.getAnimations().find((a) => a.id === "lei-disclosure");
        const closed = d.offsetHeight;
        s.click();
        const first = move();
        if (!first) return "missing disclosure transition";
        first.pause();
        first.currentTime = first.effect.getTiming().duration / 2;
        const mid = d.offsetHeight;
        s.click();
        const last = move();
        const start = parseFloat(last.effect.getKeyframes()[0].height);
        last.finish();
        await last.finished;
        return [mid > closed, Math.abs(mid - start) < 1, d.open, d.offsetHeight === closed, !d.classList.contains("closing")];
      });
      assert.deepEqual(result, [true, true, false, true, true]);
    });

    await t.test("hiding the window settles a pending close without replaying it", async (t) => {
      const page = await open(t);
      const result = await page.evaluate(async () => {
        const d = document.querySelector("details.profile-more"), s = d.querySelector("summary");
        const move = () => d.getAnimations().find((a) => a.id === "lei-disclosure");
        s.click();
        const opening = move();
        opening.finish();
        await opening.finished;
        s.click();
        move().pause();
        window.magpieWindowVisibility(false);
        window.magpieWindowVisibility(true);
        return [d.open, !!move(), d.classList.contains("closing")];
      });
      assert.deepEqual(result, [false, false, false]);
    });

    await t.test("app and system preferences settle motion and keep keyboard activation", async (t) => {
      const page = await open(t);
      await page.evaluate(async () => {
        await window.show("providers");
        const move = document.querySelector("#view-providers").getAnimations().find((a) => a.id === "lei-page");
        move.pause();
        window.holdStill(true);
      });
      const playing = () => page.evaluate(() => document.getAnimations().some((a) => a.id.startsWith("lei-")));
      assert.equal(await playing(), false);
      await page.locator("#nav > button[data-view=agents]").click();
      const summary = page.locator(".profile-more > summary");
      await summary.press("Enter");
      assert.equal(await summary.evaluate((e) => e.parentElement.open), true);
      assert.equal(await playing(), false);
      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.evaluate(() => window.holdStill(false));
      await summary.press("Space");
      assert.equal(await summary.evaluate((e) => e.parentElement.open), false);
      assert.equal(await page.evaluate(async () => {
        await window.show("providers");
        return document.getAnimations().some((a) => a.id.startsWith("lei-"));
      }), false);
    });

    await t.test("without the animation API, navigation and native toggles still work", async (t) => {
      const page = await open(t, 1024, "?view=agents", () => { delete window.Animation; });
      const result = await page.evaluate(async () => {
        const d = document.querySelector("details.profile-more");
        d.querySelector("summary").click();
        await window.show("providers");
        return [document.body.classList.contains("lei-motion"), d.open, document.querySelector("#view-providers").hidden];
      });
      assert.deepEqual(result, [false, true, false]);
    });

    await t.test("reversing a dialog keeps its displayed frame, form and original focus target", async (t) => {
      const page = await open(t);
      const result = await page.evaluate(async () => {
        const m = document.querySelector("#modal"), d = m.firstElementChild;
        const trigger = document.querySelector("#nav > button[data-view=agents]");
        const open = () => {
          const form = document.createElement("div");
          form.innerHTML = '<h2>Name</h2><input id="name">';
          window.openModal(form);
        };
        const animations = () => [...m.getAnimations(), ...d.getAnimations()];
        const seek = (fraction) => {
          for (const a of animations()) {
            a.pause();
            a.currentTime = a.effect.getTiming().duration * fraction;
          }
          const css = getComputedStyle(d);
          return [css.opacity, css.transform, css.clipPath, getComputedStyle(m).backgroundColor];
        };
        trigger.focus();
        trigger.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
        open();
        const entering = seek(.23);
        const closed = window.closeModal();
        const reversing = seek(0);
        const leaving = seek(.35);
        open();
        const reopening = seek(0);
        await closed;
        const input = d.querySelector("input");
        const focused = document.activeElement === input;
        input.value = "changed";
        const dirty = window.modalFormDirty();
        window.markModalSaved();
        const saved = !window.modalFormDirty();
        const done = window.closeModal();
        for (const a of animations()) a.finish();
        await done;
        return { entering, reversing, leaving, reopening, focused, dirty, saved, restored: document.activeElement === trigger, hidden: m.hidden };
      });
      assert.deepEqual(result.reversing, result.entering);
      assert.deepEqual(result.reopening, result.leaving);
      for (const key of ["focused", "dirty", "saved", "restored", "hidden"]) assert.equal(result[key], true, key);
    });

    await t.test("the tray keeps its own transitions", async (t) => {
      const page = await open(t, 390, "?mode=panel");
      assert.equal(await page.evaluate(() => {
        window.fitTop();
        return document.body.classList.contains("lei-motion");
      }), false);
    });
  });
}
