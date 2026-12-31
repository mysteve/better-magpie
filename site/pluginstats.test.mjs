// node --test site/: Discover's counts (pluginstats.js), on a D1 stood in
// for by node:sqlite.
import { test } from "node:test";
import assert from "node:assert/strict";
import { DatabaseSync } from "node:sqlite";
import { handle, RATE } from "./pluginstats.js";

// d1 is the part of D1's API pluginstats.js uses
function d1() {
  const db = new DatabaseSync(":memory:");
  const stmt = (sql, args = []) => ({
    bind: (...a) => {
      if (a.length > 100) throw new Error("D1 binds at most 100 values");
      return stmt(sql, a);
    },
    run: async () => (db.prepare(sql).run(...args), { success: true }),
    first: async () => db.prepare(sql).get(...args) ?? null,
    all: async () => ({ results: db.prepare(sql).all(...args) }),
    async exec() {
      return /^\s*(SELECT|.*RETURNING)/is.test(sql) ? this.all() : this.run().then(() => ({ results: [] }));
    },
  });
  return {
    prepare: (sql) => stmt(sql),
    async batch(list) {
      db.exec("BEGIN");
      try {
        const out = [];
        for (const s of list) out.push(await s.exec());
        db.exec("COMMIT");
        return out;
      } catch (e) {
        db.exec("ROLLBACK");
        throw e;
      }
    },
  };
}

const store = new Map();
globalThis.caches = {
  default: {
    match: async (req) => (store.has(req.url) ? new Response(store.get(req.url)) : undefined),
    put: async (req, res) => void store.set(req.url, await res.text()),
  },
};
const ctx = { waitUntil: (p) => p };
const id = (n) => n.toString(16).padStart(32, "0");
const DAY = 864e5;
const T0 = Date.parse("2026-11-10T12:00:00Z");

function ask(env, path, body, now = T0, ip = "203.0.113.1") {
  const req = new Request("https://usemagpie.ai" + path, {
    method: body === undefined ? "GET" : "POST",
    headers: { "CF-Connecting-IP": ip, "Content-Type": "application/json" },
    body: body === undefined ? undefined : typeof body === "string" ? body : JSON.stringify(body),
  });
  return handle(req, env, ctx, now);
}
async function counts(env, now = T0) {
  store.clear();
  return (await (await ask(env, "/api/plugins/stats", undefined, now)).json()).plugins;
}

test("a like is one per id, can be taken back, and counts the id as a user", async () => {
  const env = { PLUGINS: d1() };
  const like = async (n, on) => (await (await ask(env, "/api/plugins/like", { id: id(n), plugin: "opencode-a", on })).json()).likes;
  assert.equal(await like(1, true), 1);
  assert.equal(await like(1, true), 1);
  assert.equal(await like(2, true), 2);
  assert.equal(await like(1, false), 1);
  assert.deepEqual(await counts(env), { "opencode-a": { users: 2, new: 2, likes: 1 } });
});

test("an address makes RATE asks an hour", async () => {
  const env = { PLUGINS: d1() };
  for (let i = 0; i < RATE; i++)
    assert.equal((await ask(env, "/api/plugins/like", { id: id(i), plugin: "opencode-a", on: true })).status, 200);
  assert.equal((await ask(env, "/api/plugins/like", { id: id(99), plugin: "opencode-a", on: true })).status, 429);
  // another address, or the next hour, is let through
  assert.equal((await ask(env, "/api/plugins/like", { id: id(99), plugin: "opencode-a", on: true }, T0, "198.51.100.2")).status, 200);
  assert.equal((await ask(env, "/api/plugins/like", { id: id(98), plugin: "opencode-a", on: true }, T0 + 36e5)).status, 200);
});

test("without the database, the counts are refused, not made up", async () => {
  assert.equal((await ask({}, "/api/plugins/stats")).status, 503);
  assert.equal(await handle(new Request("https://usemagpie.ai/api/plugins/other"), {}, ctx), null);
});
