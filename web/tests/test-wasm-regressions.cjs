"use strict";

const assert = require("node:assert/strict");
const { test } = require("node:test");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const { createVirtualFs } = require("../fs-shim.js");
const { createUtauTTSAssetPaths } = require("../../qt/wasm/asset-paths.js");
const UtteranceCore = require("../../qt/qml/UtteranceCore.js");
const UnitOverrides = require("../../qt/qml/UnitOverrides.js");
const QmlCore = require("../../qt/qml/QmlCore.js");
const EditorValues = require("../../qt/qml/EditorValues.js");
const HistoryCore = require("../../qt/qml/HistoryCore.js");
const root = path.join(__dirname, "..", "..");
const source = name => fs.readFileSync(path.join(root, name), "utf8");
// .pragma libraryのQMLスクリプトを、.importの代わりにimportsを渡して読む。
const qmlScript = (name, imports, exportsExpression) => vm.runInNewContext(
  source(name).replace(/^\uFEFF?\.pragma library\s*/, "").replace(/^\.import .*$/gm, "")
    + "\n" + exportsExpression, { ...imports });
const FlagUtils = qmlScript("qt/qml/FlagUtils.js", {},
  "({ decodeEntries, encodeEntries, formatEntries, applyChanges, withoutPhraseFlags })");
const moraUnits = count => Array.from({ length: count }, (_, position) => ({ position, role: "mora" }));

function callbackCall(vfs, method, ...args) {
  let value;
  vfs[method](...args, (error, result) => {
    if (error) throw error;
    value = result;
  });
  return value;
}

test("FS detects same-size writes and invalidates stat after both truncate forms", () => {
  const vfs = createVirtualFs();
  vfs.mountText("/tmp/out.txt", "old");
  const before = vfs.fileVersions().get("/tmp/out.txt");
  assert.equal(vfs._stat("/tmp/out.txt").size, 3);
  const fd = vfs._open("/tmp/out.txt", vfs.constants.O_RDWR);
  callbackCall(vfs, "write", fd, new TextEncoder().encode("new"), 0, 3, 0);
  assert.notEqual(vfs.fileVersions().get("/tmp/out.txt"), before);
  vfs._truncate("/tmp/out.txt", 1);
  assert.equal(vfs._stat("/tmp/out.txt").size, 1);
  callbackCall(vfs, "ftruncate", fd, 5);
  assert.equal(vfs._fstat(fd).size, 5);
});

test("FS append/exclusive creation and failed rename preserve existing data", () => {
  const vfs = createVirtualFs();
  vfs.mountText("/tmp/file", "a");
  const fd = vfs._open("/tmp/file", vfs.constants.O_WRONLY | vfs.constants.O_APPEND);
  callbackCall(vfs, "write", fd, new Uint8Array([98]), 0, 1, null);
  assert.equal(new TextDecoder().decode(vfs.readFile("/tmp/file")), "ab");
  assert.throws(() => vfs._open("/tmp/file", vfs.constants.O_CREAT | vfs.constants.O_EXCL), { code: "EEXIST" });
  assert.throws(() => vfs._rename("/tmp/file", "/missing/file"), { code: "ENOENT" });
  assert.equal(vfs._stat("/tmp/file").size, 2);
  vfs._rename("/tmp/file", "/tmp/file");
  assert.equal(vfs._stat("/tmp/file").size, 2);
});

test("FS chunked writes reuse capacity without exposing unused bytes", () => {
  const vfs = createVirtualFs();
  const fd = vfs._open("/out.wav", vfs.constants.O_WRONLY | vfs.constants.O_CREAT);
  const chunk = new Uint8Array(8192).fill(37);
  const buffers = new Set();
  for (let i = 0; i < 128; i++) {
    callbackCall(vfs, "write", fd, chunk, 0, chunk.length, null);
    const data = vfs.readFile("/out.wav");
    buffers.add(data.buffer);
    assert.equal(data.length, (i + 1) * chunk.length);
    assert.equal(vfs._fstat(fd).size, data.length);
  }
  assert.ok(buffers.size <= 8);
  assert.ok(vfs.readFile("/out.wav").every(value => value === 37));
});

test("FS growth and truncation zero holes and preserve mounted slice bounds", () => {
  const vfs = createVirtualFs();
  const original = new Uint8Array([99, 1, 2, 99]);
  vfs.mountFile("/file", original.subarray(1, 3));
  const fd = vfs._open("/file", vfs.constants.O_RDWR);
  callbackCall(vfs, "write", fd, new Uint8Array([3]), 0, 1, 4);
  assert.deepEqual(Array.from(vfs.readFile("/file")), [1, 2, 0, 0, 3]);
  assert.deepEqual(Array.from(original), [99, 1, 2, 99]);
  vfs._truncate("/file", 1);
  callbackCall(vfs, "ftruncate", fd, 5);
  assert.deepEqual(Array.from(vfs.readFile("/file")), [1, 0, 0, 0, 0]);
  const append = vfs._open("/file", vfs.constants.O_WRONLY | vfs.constants.O_APPEND);
  callbackCall(vfs, "write", append, new Uint8Array([7]), 0, 1, 0);
  assert.equal(vfs._fstat(fd).size, 6);
  vfs._open("/file", vfs.constants.O_WRONLY | vfs.constants.O_TRUNC);
  assert.equal(vfs._fstat(fd).size, 0);
  callbackCall(vfs, "write", fd, new Uint8Array([8]), 0, 1, 2);
  assert.deepEqual(Array.from(vfs.readFile("/file")), [0, 0, 8]);
});

test("remote FS directory discovery and exclusive checks do not download WAVs", () => {
  let downloads = 0;
  const previous = global.XMLHttpRequest;
  global.XMLHttpRequest = class {
    open() {}
    send() { downloads++; this.status = 200; this.response = new Uint8Array([1, 2]).buffer; }
  };
  try {
    const vfs = createVirtualFs({ remote: {
      prefix: "/voice", baseURL: "/assets/", files: { "bank/oto.ini": 2, "bank/a.wav": 2 },
    } });
    assert.deepEqual(vfs._readdir("/voice/bank"), ["oto.ini", "a.wav"]);
    assert.equal(vfs._stat("/voice/bank/a.wav").size, 2);
    vfs._open("/voice/bank", vfs.constants.O_DIRECTORY);
    assert.throws(() => vfs._open("/voice/bank/a.wav", vfs.constants.O_CREAT | vfs.constants.O_EXCL), { code: "EEXIST" });
    assert.equal(downloads, 0);
    vfs._open("/voice/bank/a.wav", 0);
    vfs._open("/voice/bank/a.wav", 0);
    assert.equal(downloads, 1);
  } finally { global.XMLHttpRequest = previous; }
});

test("remote FS prefetch is bounded, deduplicated and leaves failures retryable", async () => {
  const originalFetch = global.fetch;
  const originalXHR = global.XMLHttpRequest;
  let active = 0, maximum = 0, requests = 0, synchronous = 0;
  const files = Object.fromEntries(Array.from({length: 20}, (_, i) => ["bank/" + i + ".wav", 2]));
  global.fetch = async url => {
    requests++;
    active++;
    maximum = Math.max(maximum, active);
    await new Promise(resolve => setImmediate(resolve));
    active--;
    return {ok: !url.endsWith("19.wav"), arrayBuffer: async () => new Uint8Array([1, 2]).buffer};
  };
  global.XMLHttpRequest = class {
    open() {}
    send() { synchronous++; this.status = 200; this.response = new Uint8Array([3, 4]).buffer; }
  };
  try {
    const vfs = createVirtualFs({remote: {prefix: "/voice", baseURL: "/assets/", files}});
    vfs.mountFile("/voice/bank/0.wav", new Uint8Array([7, 8]));
    const paths = Object.keys(files).map(path => "/voice/" + path);
    await vfs.prefetchFiles([...paths, paths[1], "/voice/bank/unknown.wav"]);
    assert.equal(requests, 19);
    assert.ok(maximum > 1 && maximum <= 8);
    assert.deepEqual(Array.from(vfs.readFile(paths[0])), [7, 8]);
    assert.deepEqual(Array.from(vfs.readFile(paths[1])), [1, 2]);
    assert.equal(synchronous, 0);
    assert.deepEqual(Array.from(vfs.readFile(paths[19])), [3, 4]);
    assert.equal(synchronous, 1);
    await vfs.prefetchFiles(paths);
    await createVirtualFs({remote: {prefix: "/voice", baseURL: "/assets/", files}}).prefetchFiles(paths, () => true);
    assert.equal(requests, 19);
  } finally { global.fetch = originalFetch; global.XMLHttpRequest = originalXHR; }
});

test("Worker waits for candidate prefetch before synthesis and still mirrors output", async () => {
  const vfs = createVirtualFs();
  const calls = [], messages = [];
  let completePrefetch;
  vfs.prefetchFiles = paths => {
    calls.push("fetch:" + paths[0]);
    return new Promise(resolve => { completePrefetch = resolve; });
  };
  const context = vm.createContext({
    importScripts() {}, console, Uint8Array, URL, testFs: vfs,
    location: {href: "https://example.test/app/engine-worker.js"}, createUtauTTSAssetPaths,
    self: {postMessage(message) { messages.push(message); }},
    utauttsWasm: {call(method) {
      calls.push(method);
      if (method === "prefetchSources") return '{"ok":true,"result":["/voice/bank/a.wav"]}';
      vfs.mountFile("/tmp/output.wav", new Uint8Array([1, 2]));
      return '{"ok":true,"result":{}}';
    }, async callAsync(method) { return this.call(method); }},
  });
  const worker = source("qt/wasm/engine-worker.js");
  vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")), context);
  vm.runInContext("virtualFs = testFs; runtimePromise = Promise.resolve()", context);
  const pending = context.handleCall(1, "synthesize", "{}");
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(calls, ["prefetchSources", "fetch:/voice/bank/a.wav"]);
  completePrefetch();
  await pending;
  assert.deepEqual(calls, ["prefetchSources", "fetch:/voice/bank/a.wav", "synthesize"]);
  const result = messages.find(message => message.type === "callResult");
  assert.equal(result.files[0].path, "/tmp/output.wav");
});

test("Worker cancels a running synthesis without waiting for the call queue", async () => {
  const vfs = createVirtualFs();
  const calls = [], messages = [];
  let finish;
  const context = vm.createContext({
    importScripts() {}, console, Uint8Array, URL, testFs: vfs,
    location: {href: "https://example.test/app/engine-worker.js"}, createUtauTTSAssetPaths,
    self: {postMessage(message) { messages.push(message); }},
    utauttsWasm: {
      call(method) {
        calls.push(method);
        if (method === "cancelSynthesis") finish?.('{"error":"synthesis canceled"}');
        return '{"ok":true,"result":[]}';
      },
      callAsync(method) {
        calls.push(method);
        return new Promise(resolve => { finish = resolve; });
      },
    },
  });
  const worker = source("qt/wasm/engine-worker.js");
  vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")), context);
  vm.runInContext("virtualFs = testFs; runtimePromise = Promise.resolve()", context);
  const settle = () => new Promise(resolve => setImmediate(resolve));
  const send = (id, method) => context.self.onmessage({data: {type: "call", id, method, request: "{}"}});
  send(1, "synthesize");
  await settle();
  send(2, "synthesize");
  send(3, "cancelSynthesis");
  await settle();
  assert.deepEqual(calls, ["prefetchSources", "synthesize", "cancelSynthesis"]);
  const results = new Map(messages.map(message => [message.id, message.response]));
  assert.ok(results.get(1).error && results.get(2).error);
  assert.equal(results.get(3).ok, true);
  send(4, "synthesize");
  await settle();
  assert.equal(calls.at(-1), "synthesize");
});

test("Worker applies file messages in order around an asynchronous call", async () => {
  const vfs = createVirtualFs();
  const messages = [];
  const context = vm.createContext({
    importScripts() {}, console, Uint8Array, URL, testFs: vfs,
    location: {href: "https://example.test/app/engine-worker.js"}, createUtauTTSAssetPaths,
    self: {postMessage(message) { messages.push(message); }},
    utauttsWasm: {call() { return '{"ok":true,"result":{}}'; }},
  });
  const worker = source("qt/wasm/engine-worker.js");
  vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")), context);
  vm.runInContext("virtualFs = testFs", context);
  let finish;
  context.handleCall = () => new Promise(resolve => { finish = resolve; });
  context.self.onmessage({data: {type: "call", id: 1, method: "settings", request: "{}"}});
  await new Promise(resolve => setImmediate(resolve));
  context.self.onmessage({data: {type: "mountFile", path: "/tmp/late", bytes: new Uint8Array([7]).buffer}});
  assert.equal(vfs.readFile("/tmp/late"), null);
  finish();
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(Array.from(vfs.readFile("/tmp/late")), [7]);
  assert.equal(messages.length, 0);
});

test("unit edits preserve sparse identity through project state and editor preview", () => {
  const item = { utteranceId: "a", revision: 0, phonemeOverridesJson: "[]" };
  const context = sharedState([item]);
  const units = moraUnits(4);
  units[3].pitch_factor = 1;
  context.editorUnits = () => units;
  UtteranceCore.updateUnitOverride(context, 3, "pitch_factor", 2);
  UtteranceCore.updateUnitOverride(context, 1, "resampler_volume", 80);
  UtteranceCore.updateUnitOverride(context, 3, "energy_factor", 1.5);
  let values = JSON.parse(item.phonemeOverridesJson);
  assert.deepEqual(values, [
    { position: 3, role: "mora", pitch_factor: 2, energy_factor: 1.5 },
    { position: 1, role: "mora", resampler_volume: 80 },
  ]);
  const at = index => UnitOverrides.find(values, units, index);
  assert.equal(EditorValues.unitValue(units, at(3), null, 3, "pitch_factor"), 2);
  assert.equal(EditorValues.unitValue(units, at(1), null, 1, "resampler_volume"), 80);
  const preview = { index: 3, key: "pitch_factor", value: 2.2 };
  assert.equal(EditorValues.unitValue(units, at(3), preview, 3, "pitch_factor"), 2.2);
  UtteranceCore.clearUnitOverride(context, 3);
  values = JSON.parse(item.phonemeOverridesJson);
  assert.deepEqual(values, [{ position: 1, role: "mora", resampler_volume: 80 }]);
  assert.equal(EditorValues.unitValue(units, at(3), null, 3, "pitch_factor"), 1);
  assert.equal(EditorValues.unitValue(units, at(0), null, 0, "resampler_volume"), 100);
  assert.equal(UnitOverrides.update(values, units, 1, "pitch_factor", NaN)[0].pitch_factor, undefined);
  assert.equal(UnitOverrides.normalize([null, { pitch_factor: 2 }])[0].unit_index, 1);
});

test("unit overrides follow the mora and role across provisional and planned units", () => {
  const planned = [
    { position: 0, role: "mora" }, { position: 1, role: "transition" }, { position: 1, role: "mora" },
    { position: 1, role: "ending" }, { position: 1, role: "ending" },
  ];
  const provisional = [{ position: 0, role: "mora" }, { position: 1, role: "mora" }, { position: 2, role: "pause", silent: true }];
  let values = UnitOverrides.update([], planned, 2, "pitch_factor", 1.5);
  values = UnitOverrides.update(values, planned, 4, "resampler_volume", 50);
  assert.deepEqual(values, [
    { position: 1, role: "mora", pitch_factor: 1.5 },
    { position: 1, role: "ending", ordinal: 1, resampler_volume: 50 },
  ]);
  assert.equal(UnitOverrides.find(values, provisional, 1).pitch_factor, 1.5);
  assert.equal(UnitOverrides.find(values, planned, 1), null);
  assert.equal(UnitOverrides.find(values, planned, 3), null);
  assert.equal(UnitOverrides.update(values, provisional, 2, "pitch_factor", 2).length, 2);
});

test("editing a mora clears values left on its transition and endings", () => {
  const units = [{ position: 0, role: "mora" }, { position: 0, role: "ending" },
                 { position: 1, role: "transition" }, { position: 1, role: "mora" }];
  const left = [
    { position: 0, role: "ending", resampler_volume: 60, pan: 10 },
    { position: 1, role: "transition", resampler_volume: 60, offset_ms: 5 },
  ];
  assert.deepEqual(EditorValues.moraUnitIndices(units), [0, 3]);
  assert.deepEqual(UnitOverrides.update(left, units, 0, "resampler_volume", 40), [
    { position: 0, role: "ending", pan: 10 }, left[1], { position: 0, role: "mora", resampler_volume: 40 },
  ]);
  assert.deepEqual(UnitOverrides.update(left, [units[0], units[3]], 1, "resampler_volume", 40), [
    left[0], { position: 1, role: "transition", offset_ms: 5 }, { position: 1, role: "mora", resampler_volume: 40 },
  ]);
  assert.deepEqual(UnitOverrides.update(left, units, 3, "offset_ms", 9).slice(0, 2), left);
  assert.deepEqual(UnitOverrides.removeField(left, units, 0, "pan"), [
    { position: 0, role: "ending", resampler_volume: 60 }, left[1],
  ]);
  assert.deepEqual(UnitOverrides.remove(left, units, 0), [left[1]]);

  const legacy = [{ unit_index: 1, resampler_volume: 60, pan: 10 }, { unit_index: 2, resampler_volume: 60 }];
  assert.deepEqual(UnitOverrides.update(legacy, units, 0, "resampler_volume", 40), [
    { unit_index: 1, pan: 10 }, legacy[1], { position: 0, role: "mora", resampler_volume: 40 },
  ]);
  assert.deepEqual(UnitOverrides.remove(legacy, units, 0), [legacy[1]]);
  assert.deepEqual(UnitOverrides.withoutLegacy([legacy[0], left[1]]), [left[1]]);
});

test("unit flags change only the edited keys and travel as a flags string", () => {
  const g = value => ({ key: "g", value, raw_value: String(value), has_value: true });
  const B = value => ({ key: "B", value, raw_value: String(value), has_value: true });
  const before = [g(-5)];
  const after = [g(-5), B(60)];
  const plain = value => JSON.parse(JSON.stringify(value));
  assert.deepEqual(plain(FlagUtils.applyChanges([g(10)], before, after, [])), [g(10), B(60)]);
  assert.deepEqual(plain(FlagUtils.applyChanges([g(10), B(60)], after, before, [])), [g(10)]);
  const units = moraUnits(2);
  const values = UnitOverrides.update([], units, 1, "flag_entries", [g(10), B(60)]);
  assert.deepEqual(UnitOverrides.forRequest(values, FlagUtils.formatEntries),
                   [{ position: 1, role: "mora", flags: "g10B60" }]);
  assert.deepEqual(UnitOverrides.forRequest(UnitOverrides.update([], units, 0, "flag_entries", []),
                                            FlagUtils.formatEntries), []);
  const phrase = [{ flag: "P", scope: "phrase" }];
  assert.deepEqual(plain(FlagUtils.withoutPhraseFlags([g(1), { key: "P", value: 86, raw_value: "86", has_value: true }], phrase)),
                   [g(1)]);
});

test("volume edits every voiced unit and resets only VOL", () => {
  const item = { utteranceId: "a", revision: 0, phonemeOverridesJson: '[{"unit_index":0,"pitch_factor":2}]' };
  const context = sharedState([item]);
  const units = [{ position: 0, role: "mora" }, { position: 1, role: "pause", silent: true },
                 { position: 2, role: "mora" }, { position: 3, role: "mora" }];
  context.editorUnits = () => units;
  const indices = EditorValues.moraUnitIndices(units);
  assert.deepEqual(indices, [0, 2, 3]);
  UtteranceCore.updateAllUnitOverrides(context, units, indices, "resampler_volume", 70);
  UtteranceCore.updateUnitOverride(context, 3, "resampler_volume", 120);
  let values = JSON.parse(item.phonemeOverridesJson);
  assert.equal(EditorValues.commonUnitValue(units, values, "resampler_volume", UnitOverrides.findByUnit), 70);
  assert.equal(EditorValues.unitValue(units, UnitOverrides.find(values, units, 1), null, 1, "resampler_volume"), 100);
  UtteranceCore.clearAllUnitOverrides(context, "resampler_volume");
  values = JSON.parse(item.phonemeOverridesJson);
  assert.deepEqual(values, [{ position: 0, role: "mora", pitch_factor: 2 }]);
  assert.equal(EditorValues.commonUnitValue(units, values, "resampler_volume", UnitOverrides.findByUnit), 100);
});

test("Worker mirrors same-size output rewrites, excludes source WAVs and reports deletion", async () => {
  const vfs = createVirtualFs();
  vfs.mountText("/tmp/out.txt", "old");
  const messages = [];
  const context = vm.createContext({
    importScripts() {}, console, Uint8Array, URL, testFs: vfs,
    location: { href: "https://example.test/app/engine-worker.js" }, createUtauTTSAssetPaths,
    self: { postMessage(message) { messages.push(message); } },
    utauttsWasm: { call() {
      vfs.mountText("/tmp/out.txt", "new");
      vfs.mountFile("/voice/bank/a.wav", new Uint8Array([1, 2]));
      vfs._unlink("/tmp/deleted.txt");
      return '{"ok":true,"result":{}}';
    } },
  });
  const worker = source("qt/wasm/engine-worker.js");
  vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")), context);
  vfs.mountText("/tmp/deleted.txt", "bye");
  vm.runInContext("virtualFs = testFs", context);
  await context.handleCall(1, "writeSidecars", "{}");
  const result = messages.find(message => message.type === "callResult");
  assert.deepEqual(Array.from(result.files, file => file.path), ["/tmp/out.txt"]);
  assert.deepEqual(Array.from(result.removed), ["/tmp/deleted.txt"]);
  assert.equal(new TextDecoder().decode(result.files[0].bytes), "new");
});

test("Worker failure after ready completes pending calls and preserves queued results", async () => {
  let worker;
  const context = vm.createContext({
    URL, URLSearchParams, Uint8Array, console: { error() {} }, createVirtualFs,
    location: { href: "https://example.test/app/index.html", search: "" },
    Worker: class { constructor() { worker = this; } postMessage() {} terminate() { this.terminated = true; } },
  });
  context.window = context;
  context.utauttsAssetPaths = createUtauTTSAssetPaths(context.location.href);
  vm.runInContext(source("qt/wasm/engine-loader.js"), context);
  worker.onmessage({ data: { type: "ready" } });
  await context.utauttsEngineReady;
  context.utauttsCallAsync("synthesize", "{}", 4);
  worker.onerror({ message: "worker crashed" });
  assert.equal(worker.terminated, true);
  assert.equal(context.utauttsPendingResults[0].id, 4);
  context.utauttsFlushPendingResults(); // Qt module not attached yet.
  assert.equal(context.utauttsPendingResults.length, 1);
  const completed = [];
  context.utauttsQtModule = { _utauttsCallCompleted() {
    completed.push({ id: context.utauttsPendingResultId, result: JSON.parse(context.utauttsPendingResultJson) });
  } };
  context.utauttsFlushPendingResults();
  assert.equal(completed[0].result.error, "worker crashed");
  context.utauttsCallAsync("synthesize", "{}", 5);
  assert.equal(completed[1].id, 5);
  assert.equal(completed[1].result.ok, false);
});

test("utauttsMediaEnded waits for the ended event before reporting playback completion", () => {
  const listeners = new Map();
  class FakeAudio {
    constructor() {
      this.ended = false;
      this.currentTime = 0;
      this.duration = 1.5;
      this.volume = 1;
      this.src = "";
    }
    addEventListener(type, fn) {
      const list = listeners.get(type) || [];
      list.push(fn);
      listeners.set(type, list);
    }
    play() { return Promise.resolve(); }
    pause() {}
  }
  let urlCount = 0;
  const FakeURL = class extends URL {};
  FakeURL.createObjectURL = () => `blob:test-${++urlCount}`;
  FakeURL.revokeObjectURL = () => {};
  const context = vm.createContext({
    URL: FakeURL, URLSearchParams, Uint8Array, Blob, Audio: FakeAudio,
    console: { error() {}, warn() {} }, createVirtualFs,
    location: { href: "https://example.test/app/index.html", search: "" },
    Worker: class { postMessage() {} terminate() {} },
  });
  context.window = context;
  context.utauttsAssetPaths = createUtauTTSAssetPaths(context.location.href);
  vm.runInContext(source("qt/wasm/engine-loader.js"), context);
  context.utauttsFs.mountFile("/tmp/out.wav", new Uint8Array([82, 73, 70, 70]));

  context.utauttsMediaPlay("file:///tmp/out.wav", 1, false, 0);
  context.utauttsMediaPause();
  context.utauttsMediaPlay("file:///tmp/out.wav", 1, false, 700);
  assert.equal(context.utauttsAudio.currentTime, 0.7);
  assert.equal(context.utauttsAudio.src, "blob:test-1");
  context.utauttsFs.mountFile("/tmp/out.wav", new Uint8Array([82, 73, 70, 70]));
  context.utauttsMediaPlay("file:///tmp/out.wav", 1, false, 0);
  assert.equal(context.utauttsAudio.currentTime, 0);
  assert.equal(context.utauttsAudio.src, "blob:test-2");

  context.utauttsAudio.currentTime = 1.5;
  context.utauttsAudio.ended = true;
  // Polling before the browser dispatches the ended event must not advance the queue yet.
  assert.equal(context.utauttsMediaEnded(), false);

  for (const fn of listeners.get("ended") || []) fn();
  assert.equal(context.utauttsMediaEnded(), true);

  context.utauttsMediaStop();
  assert.equal(context.utauttsMediaEnded(), false);
  // A stale ended event after stop must not re-mark playback as ended.
  for (const fn of listeners.get("ended") || []) fn();
  assert.equal(context.utauttsMediaEnded(), false);
});

function sharedState(items) {
  const context = {
    console,
    utterances: { get count() { return items.length; }, get(i) { return items[i]; },
      setProperty(i, key, value) { items[i][key] = value; } },
    prosodyPreviewTimer: { restart() {} },
    player: { stop() {} },
    Qt: { callLater() {} },
  };
  context.selectedIndex = 0;
  context.appBackend = { busy: false, error: "", predictProsody() {} };
  context.pendingProsodyInFlight = false;
  context.synthesisUnits = [];
  context.decodeSequence = QmlCore.decodeSequence;
  context.copySequence = QmlCore.copySequence;
  context.current = () => QmlCore.currentUtterance(context.utterances, context.selectedIndex);
  context.utteranceIndex = id => QmlCore.utteranceIndex(context.utterances, id);
  context.beginHistoryChange = () => {};
  context.historyGroupKey = "";
  context.historyGroupStarted = false;
  context.markUtteranceDirty = () => {};
  context.scheduleAutoPreview = () => {};
  context.window = context;
  context.overrides = UnitOverrides;
  context.qt = context.Qt;
  return context;
}

test("settings stay in the draft until applied, write only changed fields and reset from backend defaults", () => {
  const settings = qmlScript("qt/qml/SettingsIO.js", { QmlCore }, "({ loadCurrent, applySettings, reset })");
  const saved = { intonation_strength: 4 };
  const writes = [];
  const backend = {
    previewCacheFileCount: 64, defaultModelId: "none", exportDirectory: "/exports",
    defaultExportDirectory: "/documents/UtauTTS",
    models: [{ id: "en-model", language: "en" }, { id: "ja-model", language: "ja" }],
    settingDefinitions: [
      { id: "intonation_strength", default: 2 },
      { id: "boundary_tone", default: true },
      { id: "alias_policy", default: "auto" },
      { id: "pause_duration_ms", default: 180 },
      { id: "" },
      null,
    ],
    synthesisSetting: (id, fallback) => saved[id] ?? fallback,
    setSynthesisSetting(id, value) {
      writes.push([id, value]);
      saved[id] = value;
    },
    setPreviewCacheFileCount(value) {
      writes.push(["previewCacheFileCount", value]);
      backend.previewCacheFileCount = value;
    },
    defaultSettingValue: field => ({ previewCacheFileCount: 32 })[field],
  };
  const draft = {};
  const initial = { intonation_strength: 4, boundary_tone: true, alias_policy: "auto", pause_duration_ms: 180 };
  const edited = { intonation_strength: 0, boundary_tone: false, alias_policy: "cv-only" };
  const editDraft = () => {
    draft.previewCacheFileCount = 40;
    draft.synthesisSettings = { ...draft.synthesisSettings, ...edited };
  };

  settings.loadCurrent(draft, backend);
  assert.deepEqual({ ...draft.synthesisSettings }, initial);
  settings.applySettings(draft, backend);
  assert.deepEqual(writes, [], "unchanged settings must not be written");
  editDraft();
  settings.loadCurrent(draft, backend);
  assert.deepEqual({ ...draft.synthesisSettings }, initial);
  assert.equal(draft.previewCacheFileCount, 64);
  assert.deepEqual(writes, [], "discarded edits must not be written");

  editDraft();
  settings.applySettings(draft, backend);
  const expected = [["previewCacheFileCount", 40], ...Object.entries(edited)];
  assert.deepEqual(writes, expected);
  settings.applySettings(draft, backend);
  assert.deepEqual(writes, expected, "applying twice must not rewrite fields");
  settings.loadCurrent(draft, backend);
  assert.deepEqual({ ...draft.synthesisSettings }, { ...initial, ...edited });

  for (const field of ["previewCacheFileCount", "defaultModelId", "exportDirectory"])
    settings.reset(draft, field, backend);
  assert.equal(draft.previewCacheFileCount, 32);
  assert.equal(draft.defaultModelId, "ja-model");
  assert.equal(draft.exportDirectory, "/documents/UtauTTS");
});

test("settings save each changed group once in backend argument order", () => {
  const settings = qmlScript("qt/qml/SettingsIO.js", { QmlCore }, "({ loadCurrent, applySettings })");
  const calls = [];
  const backend = {
    defaultModelId: "none", defaultTone: "A4", defaultAliasPolicy: "auto",
    defaultRenderer: "world", defaultResampler: "", defaultWavtool: "", defaultFlagEntries: "[]",
    exportTextWithWav: false, exportLabWithWav: false, exportTextEncoding: "utf-8",
    setSynthesisDefaults(...values) { calls.push(values); },
    setRendererDefaults(...values) { calls.push(values); },
    setExportSettings(...values) { calls.push(values); },
  };
  const draft = {};
  settings.loadCurrent(draft, backend);
  Object.assign(draft, { defaultTone: "", defaultAliasPolicy: "cv-only",
    defaultRenderer: "classic", defaultResampler: "demo", exportLabWithWav: true });
  settings.applySettings(draft, backend);
  settings.applySettings(draft, backend);
  assert.deepEqual(calls, [["none", "", "cv-only"], ["classic", "demo", "", "[]"], [false, true, "utf-8"]]);
});

test("preview and synthesis share the edited reading, timing, and pitch options", () => {
  const requests = qmlScript("qt/qml/SynthesisRequest.js", { FlagUtils, UnitOverrides }, "({ synthesis, prosody })");
  const ctx = { host: {
    decodeSequence: QmlCore.decodeSequence, hasManualPitch: () => false,
    hasManualMoraDurations: () => true, normalizeAliasPolicy: value => value,
    effectiveRenderer: value => value, addSynthesisSettings() {}, appBackend: { dictionaryEntries: [] },
  }, voicebankFallback: "bank" };
  const item = { content: "a", reading: "あ", phonemizer: "auto", language: "ja", modelId: "none",
    moraDuration: 120, pauseDuration: 0, moraDurationsJson: "[76]", intonation: 0, applyPitch: false };
  const full = requests.synthesis(item, ctx);
  const preview = requests.prosody(item, "id", ctx);
  for (const key of Object.keys(preview)) {
    if (!["request_id", "model_path"].includes(key))
      assert.deepEqual(preview[key], full[key], key);
  }
  assert.deepEqual(full.mora_durations_ms, [76]);
  assert.equal(preview.voicebank_id, "bank");
  assert.equal(preview.apply_pitch, false);
  assert.equal(full.pause_duration_ms, 0);
});

test("synthesis requests preserve both pitch layers and the frame sample interval", () => {
  const synthesis = qmlScript("qt/qml/SynthesisRequest.js", { FlagUtils, UnitOverrides }, "synthesis");
  const host = {
    decodeSequence: QmlCore.decodeSequence, hasManualPitch: () => true,
    hasManualMoraDurations: () => false,
    normalizeAliasPolicy: value => value,
    effectiveRenderer: value => value,
    addSynthesisSettings() {}, appBackend: { dictionaryEntries: [] },
  };
  const item = {
    content: "あ、い", reading: "ア、イ", applyPitch: true, autoFrameMs: 20,
    pointsJson: "[100,999,-50]", pitchFramesJson: "[0,25,0]",
    moraeJson: '[{"mora":"ア"},{"pause":true},{"mora":"イ"}]',
  };
  const manual = () => JSON.parse(JSON.stringify(synthesis(item, { host }).manual_pitch || null));
  const points = [{ position: 0, mora: "ア", cents: 100 }, { position: 2, mora: "イ", cents: -50 }];
  assert.deepEqual(manual(), { version: 1, reading: item.reading, mode: "frames",
    points, frame_ms: 20, frames: [0, 25, 0] });
  item.pitchFramesJson = "[]";
  assert.deepEqual(manual(), { version: 1, reading: item.reading, mode: "offset", points });
  item.pitchFramesJson = "[25]";
  item.pointsJson = "[]";
  item.autoFrameMs = 0;
  assert.deepEqual(manual(), { version: 1, reading: item.reading, mode: "frames",
    frame_ms: 10, frames: [25] });
  item.applyPitch = false;
  assert.equal(manual(), null);
});

test("pitch history restores pitch application and the saved project state", () => {
  for (const edit of [{ pointsJson: "[100]", manualPitchEdited: true },
                      { pitchFramesJson: "[100]", manualPitchEdited: true }, {}]) {
    const item = {
      utteranceId: "a", content: "あ", language: "ja", phonemizer: "auto",
      reading: "ア", moraeJson: '[{"mora":"ア"}]',
      pointsJson: "[0]", pitchFramesJson: "[]", moraDurationsJson: "[]", moraPositionsJson: "[]",
      autoPointsJson: "[]", autoPitchFramesJson: "[]", autoFrameMs: 10,
      autoMoraDurationsJson: "[]", autoMoraPositionsJson: "[]", phonemeOverridesJson: "[]",
      manualPitchEdited: false, manualMoraDurationEdited: false, trainingAccepted: false,
      labEntryId: "", voicebankId: "voice", imagePath: "", modelId: "none", aliasPolicy: "auto",
      tone: "", color: "", moraDuration: 120, pauseDuration: 180, leadingPreutterance: 0,
      intonation: 1, applyPitch: false, revision: 0,
    };
    const host = sharedState([item]);
    host.undoStack = [];
    host.redoStack = [];
    host.clearPlayback = () => {};
    host.selectUtterance = () => {};
    host.markUtteranceDirty = () => item.revision++;
    Object.defineProperties(host, {
      canUndo: { get: () => host.undoStack.length > 0 },
      canRedo: { get: () => host.redoStack.length > 0 },
    });
    const context = { window: host, utterances: host.utterances,
      mergeTimer: { restart() {}, stop() {} } };
    host.savedProjectFingerprint = HistoryCore.editableFingerprint(context);
    HistoryCore.beginHistoryChange(context, "pitch:a", false);
    Object.assign(item, edit, { applyPitch: true });
    HistoryCore.undo(context);
    assert.equal(item.applyPitch, false);
    assert.equal(item.manualPitchEdited, false);
    assert.equal(host.projectDirty, false);
    HistoryCore.redo(context);
    assert.equal(item.applyPitch, true);
    for (const [key, value] of Object.entries(edit))
      assert.equal(item[key], value);
    assert.equal(host.projectDirty, true);
  }
});

test("shared controller rejects outdated prosody and resolves moved utterances by identity", () => {
  const items = [ { utteranceId: "a", revision: 2 }, { utteranceId: "b", revision: 0 } ];
  const context = sharedState(items);
  context.pendingProsodyRequestId = "request";
  context.pendingProsodyUtteranceId = "a";
  context.pendingProsodyRevision = 1;
  context.appBackend.prosodyRequestId = "request";
  context.appBackend.prosodyJson = '{"reading":"old","morae":[]}';
  context.applyPronunciation = (index, reading) => { items[index].reading = reading; };
  context.applyAutomaticProsody = () => {};
  context.applyAutomaticFramePitch = () => {};
  context.prepareVoice = () => {};
  context.scheduleExtendedEditorWaveform = () => {};
  UtteranceCore.handleProsodyChanged(context);
  assert.equal(items[0].reading, undefined);
  context.pendingProsodyRevision = 2;
  items.reverse();
  UtteranceCore.handleProsodyChanged(context);
  assert.equal(items[1].reading, "old");
  assert.equal(items[0].reading, undefined);
});

test("shared controller coalesces identical prosody requests and retries busy Backend", () => {
  const context = sharedState([{ utteranceId: "a", revision: 1, content: "hello", moraeJson: "[]" }]);
  let requests = 0;
  context.buildProsodyRequest = () => ({});
  context.appBackend.predictProsody = () => requests++;
  UtteranceCore.requestProsodyPreview(context, 0);
  UtteranceCore.requestProsodyPreview(context, 0);
  assert.equal(requests, 1);
  context.utterances.get(0).revision++;
  context.appBackend.busy = true;
  UtteranceCore.requestProsodyPreview(context, 0);
  assert.equal(requests, 1);
  context.appBackend.busy = false;
  UtteranceCore.requestProsodyPreview(context, 0);
  assert.equal(requests, 2);
});

test("batch export numbers utterances that share a file name", () => {
  const texts = ["あ", "あ", "あ (2)", "HELLO", "hello"];
  const items = texts.map((text, index) => ({ utteranceId: String(index), revision: 0, text }));
  const run = mode => {
    const context = sharedState(items);
    const files = [];
    Object.assign(context, {
      batchExportActive: true,
      batchExportMode: mode,
      batchArchiveActive: mode === "archive",
      batchExportDirectory: "out",
      batchExportUsedNames: {},
      batchExportCompleted: 0,
      audioFileName: item => item.text + ".wav",
      synthesizeBatchItem() {},
      finishBatchExport() { assert.fail("batch export stopped"); }
    });
    Object.assign(context.appBackend, {
      exportDirectory: "out",
      addPreviewToBatchArchive: name => files.push(name),
      savePreview: destination => files.push(destination),
      fileInDirectory: (directory, name) => directory + "/" + name,
      exportFile: (directory, name, skip) => directory + "/" + (skip ? name.replace(".wav", " (" + (skip + 1) + ").wav") : name)
    });
    for (const item of items) {
      context.pendingUtteranceId = item.utteranceId;
      context.pendingRevision = 0;
      UtteranceCore.handlePreviewReady(context);
    }
    return files.map(name => name.replace("out/", ""));
  };
  const names = ["あ.wav", "あ (2).wav", "あ (2) (2).wav", "HELLO.wav", "hello (2).wav"];
  for (const mode of ["archive", "save", "export"])
    assert.deepEqual(run(mode), names, mode);
});

test("shared controller does not display or play synthesis from an older revision or another utterance", () => {
  const item = { utteranceId: "a", revision: 2 };
  const context = sharedState([item]);
  let plays = 0;
  context.player.source = "previous";
  context.player.play = () => plays++;
  context.updateSynthesisViewFromBackend = () => {
    context.synthesisUnits = JSON.parse(context.appBackend.synthesisJson).units;
  };
  context.appBackend.previewUrl = "generated";
  context.appBackend.synthesisJson = '{"units":[{"pitch_factor":1.4}]}';
  context.pendingUtteranceId = "a";
  context.pendingRevision = 1;
  UtteranceCore.handlePreviewReady(context);
  assert.equal(context.player.source, "previous");
  assert.equal(plays, 0);
  // 古い結果の到着で、次に届いた音声の自動再生を1回だけ止める。
  assert.equal(context.autoplayPreview, false);
  context.pendingRevision = 2;
  context.pendingUtteranceId = "b";
  UtteranceCore.handlePreviewReady(context);
  assert.equal(context.synthesisUnits.length, 0);
  context.pendingUtteranceId = "a";
  context.pendingRevision = 2;
  UtteranceCore.handlePreviewReady(context);
  assert.equal(context.player.source, "generated");
  assert.equal(context.synthesisUnits[0].pitch_factor, 1.4);
  assert.equal(plays, 0);
  assert.equal(context.autoplayPreview, true);
});

test("Worker excludes the internal cache from mirroring and stores voice adaptations", async () => {
  const vfs = createVirtualFs();
  const messages = [];
  const stored = new Map();
  const context = vm.createContext({
    importScripts() {}, console, Uint8Array, URL, Response, testFs: vfs,
    location: { href: "https://example.test/app/engine-worker.js" }, createUtauTTSAssetPaths,
    self: { postMessage(message) { messages.push(message); } },
    caches: {
      async open() {
        return {
          async keys() { return Array.from(stored.keys()).map(url => ({ url })); },
          async match(req) { return stored.get(req.url || req); },
          async put(url, res) { stored.set(url, res); },
          async delete(url) { stored.delete(url); },
        };
      },
    },
    utauttsWasm: { call() {
      vfs.mountFile("/cache/UtauTTS/other/a.wav", new Uint8Array([1, 2]));
      vfs.mountText("/cache/UtauTTS/voice-adaptation/bank.json", "{}");
      vfs._unlink("/cache/UtauTTS/voice-adaptation/stale.json");
      vfs.mountText("/tmp/output.wav", "wavdata");
      return '{"ok":true,"result":{}}';
    }, async callAsync(method) { return this.call(method); } },
  });
  const worker = source("qt/wasm/engine-worker.js");
  vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")), context);
  vfs.mountText("/cache/UtauTTS/voice-adaptation/stale.json", "{}");
  stored.set("https://utautts.invalid/voice-adaptation/stale.json", new Response("{}"));
  vm.runInContext("virtualFs = testFs; runtimePromise = Promise.resolve();", context);
  await context.handleCall(1, "prepareVoice", "{}");
  const result = messages.find(message => message.type === "callResult");
  assert.deepEqual(Array.from(result.files, file => file.path), ["/tmp/output.wav"]);
  assert.deepEqual(Array.from(stored.keys()), ["https://utautts.invalid/voice-adaptation/bank.json"]);
});

test("Worker prefers the bundled voice adaptations and starts without them", async () => {
  for (const bundled of [true, false]) {
    const vfs = createVirtualFs();
    const cached = ["bank.json", "added.json"].map(name => ({ url: "https://utautts.invalid/voice-adaptation/" + name }));
    const context = vm.createContext({
      importScripts() {}, console: { warn() {} }, Uint8Array, URL, testFs: vfs,
      location: { href: "https://example.test/app/engine-worker.js" }, createUtauTTSAssetPaths, self: {},
      async fetch() { return bundled ? new Response('{"bank.json":"bundled"}') : new Response("", { status: 404 }); },
      caches: { async open() { return { async keys() { return cached; }, async match() { return new Response("cached"); } }; } },
    });
    const worker = source("qt/wasm/engine-worker.js");
    vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")) + "\nvirtualFs = testFs;", context);
    await context.loadVoiceAdaptations();
    const read = name => Buffer.from(vfs.readFile("/cache/UtauTTS/voice-adaptation/" + name)).toString();
    assert.deepEqual([read("bank.json"), read("added.json")], [bundled ? "bundled" : "cached", "cached"]);
  }
});

test("Worker loads MT WORLD with and without legacy .worker.js", async () => {
  for (const hasLegacyWorker of [false, true]) {
    const fetched = [];
    const blobURLs = [];
    let mtOptions = null;
    let configuredThreads = 0;
    class TestURL extends URL {
      static createObjectURL(blob) {
        const url = "blob:test/" + blobURLs.length;
        blobURLs.push({ url, blob });
        return url;
      }
      static revokeObjectURL() {}
    }
    const context = vm.createContext({
      console, Promise, Blob, setTimeout, clearTimeout,
      navigator: { hardwareConcurrency: 4 },
      location: { href: "https://example.test/app/engine-worker.js" },
      createUtauTTSAssetPaths,
      URL: TestURL,
      importScripts() {},
      self: { crossOriginIsolated: true, postMessage() {} },
      async fetch(url) {
        fetched.push(String(url));
        if (String(url).endsWith("utautts-world-mt.js")) {
          return {
            ok: true,
            async text() {
              return hasLegacyWorker ? 'locateFile("utautts-world-mt.worker.js")' : "new Worker(mainScriptUrlOrBlob)";
            },
          };
        }
        if (hasLegacyWorker && String(url).endsWith("utautts-world-mt.worker.js")) {
          return { ok: true, async text() { return "// worker"; } };
        }
        return { ok: false, status: 404 };
      },
      async createUtauTTSWorldMT(options) {
        mtOptions = options;
        return { module: "mt" };
      },
      async createUtauTTSWorld() {
        throw new Error("should not fall back to single-threaded WORLD");
      },
      createWorldBridge(mod) {
        return {
          mod,
          setThreads(n) { configuredThreads = n; },
        };
      },
    });
    const worker = source("qt/wasm/engine-worker.js");
    vm.runInContext(worker.slice(0, worker.indexOf("\ninit().catch(")), context);
    await context.loadWorld();
    assert.equal(configuredThreads, 4);
    assert.equal(mtOptions.mainScriptUrlOrBlob, "blob:test/0");
    assert.equal(mtOptions.locateFile("utautts-world-mt.wasm"), "https://example.test/app/web/dist/world/utautts-world-mt.wasm");
    if (hasLegacyWorker) {
      assert.equal(fetched.length, 2);
      assert.equal(mtOptions.locateFile("utautts-world-mt.worker.js"), "blob:test/1");
    } else {
      assert.equal(fetched.length, 1);
    }
  }
});

async function runSyncEngine(options = {}) {
  const paths = createUtauTTSAssetPaths("https://example.test/app/index.html");
  const engineBase = paths.engineBaseURL;
  const voiceManifest = { files: { "音源/oto.ini": 3, "音源/a.wav": 4, "音源/Rei.bmp": 2 } };
  const remotePayloads = new Map(Object.entries(options.remotePayloads || {}).map(([relative, bytes]) => [
    engineBase + "voice/" + relative.split("/").map(encodeURIComponent).join("/"),
    bytes,
  ]));
  const fetched = [], warnings = [], errors = [], remoteRequests = [], remoteMimeTypes = [];
  const goInstances = [], goRuns = [], dictDirs = [], dictFiles = new Map();
  let openJTalkOptions = null;
  let worldOptions = null;
  const jsonResponse = value => ({
    ok: true,
    status: 200,
    async json() { return value; },
    async arrayBuffer() { return new Uint8Array(0).buffer; },
  });
  const bytesResponse = bytes => ({
    ok: true,
    status: 200,
    async json() { throw new Error("not JSON"); },
    async arrayBuffer() { return new Uint8Array(bytes).buffer; },
  });
  async function fetchStub(url) {
    const value = String(url);
    fetched.push(value);
    if (value === engineBase + "voice/manifest.json") {
      if (options.voiceManifestFailure === "network") throw new Error("offline");
      if (options.voiceManifestFailure === "http") {
        return { ok: false, status: 404, async json() { throw new Error("not found"); } };
      }
      return jsonResponse(voiceManifest);
    }
    if (value === engineBase + "utautts.wasm") return bytesResponse([]);
    if (value === engineBase + "models/manifest.json") {
      return jsonResponse({ models: ["frame-intonation-tcn-v12.json"] });
    }
    if (value === engineBase + "models/frame-intonation-tcn-v12.json") return bytesResponse([1, 2, 3]);
    if (value === paths.dictManifestURL) return jsonResponse({ files: ["sys.dic"] });
    if (value === paths.dictBaseURL + "sys.dic") return bytesResponse([4, 5]);
    return {
      ok: false,
      status: 404,
      async json() { throw new Error("404 " + value); },
      async arrayBuffer() { throw new Error("404 " + value); },
    };
  }
  class WindowXHR {
    open(method, url, async) {
      if (method !== "GET" || async !== false) throw new Error("unexpected XHR " + method + " " + async);
      this.url = url;
      remoteRequests.push(url);
    }
    set responseType(value) {
      throw new Error("InvalidAccessError");
    }
    overrideMimeType(value) {
      remoteMimeTypes.push(value);
    }
    send() {
      const bytes = remotePayloads.get(this.url);
      if (!bytes) {
        this.status = 404;
        this.responseText = "";
        return;
      }
      this.status = 200;
      this.responseText = String.fromCharCode(...bytes);
    }
  }
  let context;
  context = vm.createContext({
    console: {
      log() {},
      error(...args) { errors.push(args); },
      warn(...args) { warnings.push(args); },
    },
    URL, URLSearchParams, TextEncoder, TextDecoder,
    btoa: value => Buffer.from(value, "binary").toString("base64"),
    setTimeout, clearTimeout,
    location: { href: "https://example.test/app/index.html", search: "?async=0" },
    fetch: fetchStub,
    XMLHttpRequest: WindowXHR,
    WebAssembly: { async instantiate() { return { instance: {} }; } },
    Go: class {
      constructor() {
        this.env = {};
        this.importObject = {};
        goInstances.push(this);
      }
      run(instance) {
        goRuns.push(instance);
        context.utauttsWasm = { call() { return '{"ok":true,"result":{}}'; } };
        return Promise.resolve();
      }
    },
    async createUtauTTSOpenJTalk(value) {
      openJTalkOptions = value;
      return {
        FS: {
          mkdir(path) { dictDirs.push(path); },
          writeFile(path, data) { dictFiles.set(path, Array.from(data)); },
        },
      };
    },
    createOpenJTalkBridge(module) {
      return {
        module, ready: false, path: "",
        init(path) { this.path = path; this.ready = true; },
      };
    },
    async createUtauTTSWorld(value) {
      worldOptions = value;
      return { world: true };
    },
    createWorldBridge(module) { return { module }; },
  });
  context.window = context;
  context.utauttsAssetPaths = paths;
  vm.runInContext(source("web/fs-shim.js"), context);
  vm.runInContext(source("qt/wasm/engine-loader.js"), context);
  await context.utauttsEngineReady;
  return {
    context, engineBase, fetched, warnings, errors,
    remoteRequests, remoteMimeTypes, dictDirs, dictFiles,
    openJTalkOptions, worldOptions, goInstances, goRuns,
  };
}

test("sync engine loader mounts bundled voicebank although Window XHR rejects responseType arraybuffer", async () => {
  const engine = await runSyncEngine({ remotePayloads: {
    "音源/a.wav": [0, 127, 128, 255],
    "音源/Rei.bmp": [66, 77],
  } });
  const { context, engineBase, fetched, warnings, errors } = engine;
  assert.equal(context.utauttsAsyncMode, false);
  assert.equal(warnings.length, 0);
  assert.equal(errors.length, 0);
  assert.ok(fetched.indexOf(engineBase + "voice/manifest.json")
    < fetched.indexOf(engineBase + "utautts.wasm"));
  assert.equal(context.utauttsFs.exists("/voice"), true);
  assert.deepEqual(Array.from(context.utauttsFs._readdir("/voice")), ["音源"]);
  assert.deepEqual(Array.from(context.utauttsFs._readdir("/voice/音源")),
    ["oto.ini", "a.wav", "Rei.bmp"]);
  assert.equal(context.utauttsFs._stat("/voice/音源/a.wav").size, 4);
  assert.deepEqual(Array.from(engine.remoteRequests), []);
  assert.deepEqual(Array.from(context.utauttsFs.readFile("/voice/音源/a.wav")), [0, 127, 128, 255]);
  assert.deepEqual(Array.from(engine.remoteRequests), [
    engineBase + "voice/" + encodeURIComponent("音源") + "/a.wav",
  ]);
  assert.deepEqual(Array.from(engine.remoteMimeTypes), ["text/plain; charset=x-user-defined"]);
  assert.equal(context.utauttsFileUrl("/voice/音源/Rei.bmp"),
    "data:image/bmp;base64," + Buffer.from([66, 77]).toString("base64"));
  assert.deepEqual(Array.from(context.utauttsFs.readFile("/models/frame-intonation-tcn-v12.json")),
    [1, 2, 3]);
  context.utauttsMountFile("/tmp/mirror.txt", new Uint8Array([9, 10]));
  assert.deepEqual(Array.from(context.utauttsFs.readFile("/tmp/mirror.txt")), [9, 10]);
  assert.equal(context.utauttsOpenJTalk.ready, true);
  assert.equal(context.utauttsOpenJTalk.path, "/dict");
  assert.deepEqual(Array.from(engine.dictDirs), ["/dict"]);
  assert.deepEqual(Array.from(engine.dictFiles.get("/dict/sys.dic")), [4, 5]);
  assert.equal(engine.openJTalkOptions.locateFile("utautts-openjtalk.wasm"),
    engineBase + "openjtalk/utautts-openjtalk.wasm");
  assert.equal(engine.worldOptions.locateFile("utautts-world.wasm"),
    engineBase + "world/utautts-world.wasm");
  assert.equal(context.utauttsWorld.module.world, true);
  assert.equal(engine.goInstances.length, 1);
  assert.equal(engine.goInstances[0].env.TMPDIR, "/tmp");
  assert.equal(engine.goInstances[0].env.XDG_CACHE_HOME, "/cache");
  assert.equal(engine.goRuns.length, 1);
});

test("sync engine loader warns and continues when voice manifest is unavailable", async () => {
  for (const voiceManifestFailure of ["network", "http"]) {
    const engine = await runSyncEngine({ voiceManifestFailure });
    const { context, warnings, errors } = engine;
    assert.equal(context.utauttsAsyncMode, false);
    assert.equal(warnings.length, 1);
    assert.match(String(warnings[0][0]), /bundled voice manifest unavailable/);
    assert.equal(errors.length, 0);
    assert.equal(context.utauttsFs.exists("/voice"), false);
    assert.equal(context.utauttsFs.readFile("/models/frame-intonation-tcn-v12.json").length, 3);
    assert.equal(context.utauttsOpenJTalk.ready, true);
    assert.equal(context.utauttsWorld.module.world, true);
  }
});

test("Web batch archive keeps the export active until the archive result arrives", () => {
  const flow = vm.runInNewContext(source("qt/qml/SynthesisFlow.js")
    .replace(/^\uFEFF?\.pragma library\s*/, "")
    + "\n({ finishBatchExport, handleBatchArchiveFinished })");
  const calls = [];
  const notices = [];
  const host = {
    appBackend: {
      error: "",
      closeLogOnSuccess: false,
      finishBatchArchive: () => { calls.push("finish"); return true; },
      cancelBatchArchive: () => calls.push("cancel")
    },
    translator: { tr: key => key },
    showStatusNotice: message => notices.push(message),
    batchExportActive: true,
    batchExportCancelRequested: false,
    batchExportMode: "save",
    batchArchiveActive: true,
    batchArchiveWaiting: false,
    batchArchiveFinishedName: "",
    batchExportOriginalIndex: 0,
    batchExportQueue: [0],
    batchExportCompleted: 1,
    batchExportWithSidecars: true,
    batchExportDirectory: "",
    dragExportFiles: [],
    pendingUtteranceId: "u",
    pendingRevision: 1,
    selectUtterance() {},
    closeLogWindow() {}
  };
  const ctx = {
    window: host,
    platform: { isWeb: true },
    dialogs: { batchExportProgressDialog: { close() {} } },
    utterances: { count: 0, get() { return {}; } },
    qt: { callLater() {} }
  };
  flow.finishBatchExport(ctx, true);
  assert.deepEqual(calls, ["finish"]);
  assert.equal(host.batchArchiveWaiting, true);
  assert.equal(host.batchExportActive, true);
  assert.deepEqual(notices, []);
  flow.handleBatchArchiveFinished(ctx, true, "utautts-wav.zip", "");
  assert.equal(host.batchArchiveWaiting, false);
  assert.equal(host.batchExportActive, false);
  assert.deepEqual(notices, ["main.batchExport.done"]);

  host.batchExportActive = true;
  host.batchArchiveActive = true;
  host.batchArchiveWaiting = false;
  host.batchExportMode = "save";
  host.pendingUtteranceId = "u";
  host.pendingRevision = 1;
  notices.length = 0;
  calls.length = 0;
  flow.finishBatchExport(ctx, true);
  flow.handleBatchArchiveFinished(ctx, false, "utautts-wav.zip", "sidecar failed");
  assert.equal(host.batchExportActive, false);
  assert.deepEqual(notices, ["main.batchExport.failed\nsidecar failed"]);
});
