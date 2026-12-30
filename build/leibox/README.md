# LeiBox for the Magpie window

The window uses the visual parts of two [LeiBox Vanilla packages](https://leibox.pantoria.cn/docs/installation).
The adapter in `scenes.jsx` keeps the scene composition and replaces the demo controls with the window's own state.

- [Bot Avatars](https://leibox.pantoria.cn/ai/packages/bot-avatars/vanilla.json) uses [bot-avatars 0.2.2](https://www.npmjs.com/package/bot-avatars/v/0.2.2) for the three companions on the empty assistant list.
- [Thinking Orbs](https://leibox.pantoria.cn/ai/packages/thinking-orbs/vanilla.json) uses [thinking-orbs 0.3.2](https://www.npmjs.com/package/thinking-orbs/v/0.3.2) for the searching state on manual refresh.

Both renderers are MIT licensed by Jakub Antalik. The small React-compatible renderer is Preact 10.27.2 (MIT, Jason Miller). The generated file includes the license notices. See also the [LeiBox source notice](https://leibox.pantoria.cn/copyright).

The generated ES module lives at `internal/gui/assets/vendor/leibox/scenes.js`. It is embedded by Go and loaded locally only for an empty list or a refresh. The tray and ordinary Go builds need no npm install. Page transitions, dialogs, keyboard behavior and the theme remain native to the Magpie window.

## Rebuild

Run from this directory with Node 22 or later and npm. The compatibility alias in `build.mjs` supplies the renderers' React peer dependency.

```sh
npm ci --legacy-peer-deps --ignore-scripts
npm run build
```

Run `internal/gui/tests/leibox.test.cjs` and `internal/gui/tests/leimotion.test.cjs` with the rest of the GUI Playwright suite. The tests load the shipped bundle and exercise interruption, reduced motion, rescan, disposal and the fallback when the module is unavailable.
