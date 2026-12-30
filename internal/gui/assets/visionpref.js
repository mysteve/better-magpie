// Settings › Models › Images' Image recognition row, and Speech's rows.
// app.js imports this when Settings is drawn, so it weighs nothing on the
// core.

// renderImages: the model that describes images to a model that can't see
// them — the one magpie picks, one named, or none, and then such an image
// is turned away.
window.renderImages = function renderImages(s, keep) {
  const box = $("#imagesList");
  box.replaceChildren();
  const models = s.visionModels || [];
  const named = namedIn(models);
  const r = el("div", "row pref");
  r.id = "visionRow"; // a link to it: an image description's (ownAsk)
  const who = el("div", "who");
  const v = s.vision || "";
  who.append(el("div", "name", t("Image recognition")), el("div", "sub",
    v === "off" ? t("A model that can't see images is sent none: a request with one in its latest message is turned away")
    : t("When the model in use can't see images, this one describes them to it, once for each image")));
  const b = el("button", "rt-cond on");
  const icOf = (id) => models.find((x) => x.id === id)?.icon;
  // the model picked here that magpie can't find any more is said, with
  // what describes in its place, not shown as if it were in use
  const gone = v && v === s.visionMissing;
  if (v === "off") b.append(el("span", "", t("Off")));
  else if (gone) b.append(icon("generic"), el("span", "", v + " · " + t("missing")));
  else if (v) b.append(icon(icOf(v) || "generic"), el("span", "", named(v)));
  else {
    if (s.visionAuto) b.append(icon(icOf(s.visionAuto) || "generic"));
    b.append(el("span", "", tLead("Automatic", s.visionAuto ? named(s.visionAuto) : t("no model that sees"))));
  }
  if (gone) who.append(el("div", "sub err vision-missing", s.visionAuto
    ? t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. {auto}, the automatic choice, describes images in its place. Pick another model here.", { model: v, auto: named(s.visionAuto) })
    : t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. No other model sees, so images are turned away. Pick another model here.", { model: v })));
  // a custom provider's model nothing says takes images isn't offered: say
  // where it is marked, by the editor's own words (nexnull on Discord)
  const notMarked = s.visionNotMarked || [];
  if (v !== "off") who.append(...libWay("magpie-vision", t("Give agents Magpie Image Recognition…"), "vision-mcp-lib"));
  if (notMarked.length && v !== "off") who.append(el("div", "sub vision-not-marked", t("Models of {providers} aren’t listed until marked in their provider’s {names} › {images}",
    { providers: notMarked.join(", "), names: t("Model settings"), images: t("Accepts images") })));
  b.onclick = (ev) => openPicker({ id: "", name: "", fields: [] }, { key: "vision", label: "model", value: v, options: [
    { value: "", label: t("Automatic"), note: s.visionAuto ? named(s.visionAuto) : t("no model that sees"), reset: true },
    { value: "off", label: t("Off"), note: t("no description for models that can't see"), reset: true },
    ...models.map(modelOpt)],
  onPick: (id) => { if (id !== v) savePrefs({ ...keep, vision: id }); } }, b, ev);
  const val = el("div", "val");
  val.append(b);
  if (v !== "off") sideEffortChip(val, s.visionEfforts, s.visionEffort || "", s.visionEffortNow, "vision-effort",
    "thinking off", (e) => savePrefs({ ...keep, visionEffort: e }));
  r.append(who, val);
  box.append(r);
  mcpRows(s, box);
  renderSpeech(s, keep);
};

// auto has none, and there is another to pick (gateway.Ending).
function endsLine(ends, picked, auto) {
  if (!ends) return [];
  const at = { model: ends.model, date: ends.day };
  return [el("div", "sub wraps model-ends" + (ends.past && picked ? " err" : ""),
    !ends.model ? ends.other ? t("OpenAI ended its text-to-speech models on 2027-01-06. Pick another model here.")
      : t("OpenAI ended its text-to-speech models on 2027-01-06. Add another provider that has one, such as Gemini or DeepSeek.")
    : !picked ? ends.other ? t("OpenAI ends {model} on {date}. Pick another model here before then.", at)
      : t("OpenAI ends {model} on {date}. Add another provider before then, such as Gemini or DeepSeek.", at)
    : ends.past && !auto && !ends.other ? t("OpenAI ended {model} on {date}. Add another provider, such as Gemini or DeepSeek.", at)
    : ends.past ? t("OpenAI ended {model} on {date}. Pick another model here.", at)
    : t("OpenAI ends {model} on {date}.", at))];
}

// renderSpeech: Settings › Models › Speech (Hank on Discord), the model
// speech is turned into text with and the one text is read aloud with,
// picked as Images' image generation model is: Automatic (the first one
// a provider that is on serves), Off, or a model. A pick magpie can't
// find any more is said, with what is used in its place.
function renderSpeech(s, keep) {
  const box = $("#speechList");
  if (!box) return;
  box.replaceChildren();
  for (const [key, name, none, off] of [
    ["speechToText", t("Speech to text"), t("no speech-to-text model"), t("no voice input")],
    ["textToSpeech", t("Text to speech"), t("no text-to-speech model"), t("nothing read aloud")],
  ]) {
    const models = s[key + "Models"] || [], named = namedIn(models), auto = s[key + "Auto"] || "";
    const icOf = (id) => models.find((x) => x.id === id)?.icon;
    const v = s[key] || "", gone = v && v === s[key + "Missing"];
    const r = el("div", "row pref"), who = el("div", "who");
    r.id = key + "Row";
    who.append(el("div", "name", name));
    if (gone) who.append(el("div", "sub err speech-missing", auto
      ? t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. {auto}, the automatic choice, is used in its place. Pick another model here.", { model: v, auto: named(auto) })
      : t("{model}, picked here, isn't set up any more: its provider was removed or turned off, or no longer has it. No other model serves, so a request that names no model is turned away. Pick another model here.", { model: v })));
    else who.append(...endsLine(s[key + "Ends"], v, auto));
    const b = el("button", "rt-cond on");
    b.setAttribute("aria-label", name);
    if (v === "off") b.append(el("span", "", t("Off")));
    else if (gone) b.append(icon("generic"), el("span", "", v + " · " + t("missing")));
    else if (v) b.append(icon(icOf(v) || "generic"), el("span", "", named(v)));
    else {
      if (auto) b.append(icon(icOf(auto) || "generic"));
      b.append(el("span", "", tLead("Automatic", auto ? named(auto) : none)));
    }
    b.onclick = (ev) => openPicker({ id: "", name: "", fields: [] }, { key, label: "model", value: v, options: [
      { value: "", label: t("Automatic"), note: auto ? named(auto) : none, reset: true },
      { value: "off", label: t("Off"), note: off, reset: true },
      ...models.map(modelOpt)],
    onPick: (id) => { if (id !== v) savePrefs({ ...keep, [key]: id }); } }, b, ev);
    const val = el("div", "val");
    val.append(b);
    r.append(who, val);
    box.append(r);
  }
}
