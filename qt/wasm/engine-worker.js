"use strict";

importScripts("./asset-paths.js");
const config = JSON.parse(new URL(location.href).searchParams.get("config") || "{}");
const paths = createUtauTTSAssetPaths(location.href, config);
const ENGINE_BASE = paths.engineBaseURL;
importScripts(...[
  "wasm_exec.js", "fs-shim.js", "openjtalk-bridge.js", "world-bridge.js",
  "openjtalk/utautts-openjtalk.js", "world/utautts-world.js",
].map(file => paths.engine(file)));
const VOICE_ADAPTATIONS = {
  dir: "/cache/UtauTTS/voice-adaptation/", extension: ".json",
  cache: "utautts-voice-adaptation-v1", url: "https://utautts.invalid/voice-adaptation/",
};
const RETIRED_CACHES = ["utautts-reference-index-v1", "utautts-reference-v1"];
const DICT_PATH = "/dict";
const RUNTIME_METHODS = new Set(["analyze", "predictProsody", "prepareVoice", "synthesize"]);
const MIRROR_EXTENSIONS = new Set([
  "wav", "txt", "lab", "ustx", "exo", "png", "jpg", "jpeg", "bmp", "gif",
]);

let virtualFs = null;

async function fetchAsset(url) {
  const response = await fetch(url);
  if (!response.ok) throw new Error(url + " HTTP " + response.status);
  return response;
}

function status(text) {
  self.postMessage({ type: "status", text });
}

function waitFor(predicate, timeoutMS) {
  return new Promise((resolve, reject) => {
    const deadline = Date.now() + timeoutMS;
    const tick = () => {
      if (predicate()) return resolve();
      if (Date.now() > deadline) return reject(new Error("timeout"));
      setTimeout(tick, 20);
    };
    tick();
  });
}

function snapshot() {
  return virtualFs.fileVersions();
}

function changedFiles(before) {
  const files = [];
  for (const [path, version] of virtualFs.fileVersions()) {
    if (before.get(path) === version) {
      continue;
    }
    const ext = path.slice(path.lastIndexOf(".") + 1).toLowerCase();
    if (!MIRROR_EXTENSIONS.has(ext)) {
      continue;
    }
    if (path.startsWith("/cache/")) continue;
    if (path.startsWith("/voice/") && ext === "wav") continue;
    const data = virtualFs.readFile(path);
    if (!data) continue;
    const copy = data.slice();
    files.push({ path, bytes: copy.buffer });
  }
  return files;
}

async function loadOpenJTalk() {
  status("辞書を読み込み中…");
  const openjtalk = await createUtauTTSOpenJTalk({
    locateFile: (file) => ENGINE_BASE + "openjtalk/" + file,
  });
  openjtalk.FS.mkdir(DICT_PATH);
  const dictBase = paths.dictBaseURL;
  const dictManifestURL = paths.dictManifestURL;
  const manifest = await (await fetchAsset(dictManifestURL)).json();
  let loaded = 0;
  await Promise.all(manifest.files.map(async name => {
    openjtalk.FS.writeFile(
      DICT_PATH + "/" + name,
      new Uint8Array(await (await fetchAsset(dictBase + encodeURIComponent(name))).arrayBuffer())
    );
    loaded++;
    status("辞書を読み込み中… (" + loaded + "/" + manifest.files.length + ")");
  }));
  const bridge = createOpenJTalkBridge(openjtalk);
  bridge.init(DICT_PATH);
  globalThis.utauttsOpenJTalk = bridge;
}

async function loadWorld() {
  status("WORLDを読み込み中…");
  if (self.crossOriginIsolated) {
    let mainBlobURL = null;
    let workerBlobURL = null;
    try {
      const mainText = await fetchAsset(paths.engine("world/utautts-world-mt.js")).then(r => r.text());
      mainBlobURL = URL.createObjectURL(new Blob([mainText], { type: "application/javascript" }));
      if (mainText.includes(".worker.js")) {
        const workerText = await fetchAsset(paths.engine("world/utautts-world-mt.worker.js")).then(r => r.text());
        workerBlobURL = URL.createObjectURL(new Blob([workerText], { type: "application/javascript" }));
      }
      importScripts(mainBlobURL);
      const threads = Math.min(8, Math.max(2, navigator.hardwareConcurrency || 4));
      const world = await Promise.race([
        createUtauTTSWorldMT({
          mainScriptUrlOrBlob: mainBlobURL,
          locateFile: (file) => (workerBlobURL && file.endsWith(".worker.js")) ? workerBlobURL : ENGINE_BASE + "world/" + file,
        }),
        new Promise((_, reject) => setTimeout(() => reject(new Error("multithreaded WORLD init timeout")), 5000)),
      ]);
      const bridge = createWorldBridge(world);
      if (bridge.setThreads) bridge.setThreads(threads);
      globalThis.utauttsWorld = bridge;
      return;
    } catch (error) {
      if (mainBlobURL) URL.revokeObjectURL(mainBlobURL);
      if (workerBlobURL) URL.revokeObjectURL(workerBlobURL);
      console.warn("multithreaded WORLD unavailable, falling back to single-threaded", error);
    }
  }
  const world = await createUtauTTSWorld({
    locateFile: (file) => ENGINE_BASE + "world/" + file,
  });
  globalThis.utauttsWorld = createWorldBridge(world);
}

async function loadModels() {
  status("モデルを読み込み中…");
  const manifest = await (await fetchAsset(ENGINE_BASE + "models/manifest.json")).json();
  await Promise.all((manifest.models || []).map(async name => {
    virtualFs.mountFile(
      "/models/" + name,
      new Uint8Array(await (await fetchAsset(ENGINE_BASE + "models/" + encodeURIComponent(name))).arrayBuffer())
    );
  }));
}

async function restoreFiles(store) {
  try {
    const cache = await caches.open(store.cache);
    for (const request of await cache.keys()) {
      const name = new URL(request.url).pathname.split("/").pop();
      virtualFs.mountFile(store.dir + name, new Uint8Array(await (await cache.match(request)).arrayBuffer()));
    }
  } catch (error) {
    console.warn(store.cache + " unavailable", error);
  }
}

async function loadVoiceAdaptations() {
  const bundled = fetchAsset(ENGINE_BASE + "voice-adaptation.json").then(response => response.json()).catch(error => {
    console.warn("bundled voice adaptations unavailable", error);
    return {};
  });
  await restoreFiles(VOICE_ADAPTATIONS);
  for (const [name, text] of Object.entries(await bundled)) virtualFs.mountText(VOICE_ADAPTATIONS.dir + name, text);
}

async function storeFiles(store, before) {
  const after = virtualFs.fileVersions();
  const changed = [], removed = [];
  for (const [path, version] of after)
    if (path.startsWith(store.dir) && path.endsWith(store.extension) && before.get(path) !== version) changed.push(path);
  for (const path of before.keys())
    if (path.startsWith(store.dir) && !after.has(path)) removed.push(path);
  if (changed.length === 0 && removed.length === 0) return;
  try {
    const cache = await caches.open(store.cache);
    const url = path => new URL(path.slice(store.dir.length), store.url).href;
    for (const path of changed) await cache.put(url(path), new Response(virtualFs.readFile(path).slice()));
    for (const path of removed) await cache.delete(url(path));
  } catch (error) {
    console.warn(store.cache + " was not updated", error);
  }
}

async function init() {
  status("エンジンを初期化中…");
  for (const name of RETIRED_CACHES) self.caches?.delete(name).catch(() => {});
  const go = new Go();
  go.env = { ...go.env, TMPDIR: "/tmp", XDG_CACHE_HOME: "/cache" };
  const wasm = (async () => {
    const response = await fetchAsset(ENGINE_BASE + "utautts.wasm");
    if (response.headers.get("Content-Type")?.split(";")[0].trim() === "application/wasm")
      return WebAssembly.instantiateStreaming(response, go.importObject);
    return WebAssembly.instantiate(await response.arrayBuffer(), go.importObject);
  })();
  const assets = (async () => {
    let voiceManifest = null;
    try {
      voiceManifest = await (await fetchAsset(ENGINE_BASE + "voice/manifest.json")).json();
    } catch (error) {
      console.warn("bundled voice manifest unavailable", error);
    }
    virtualFs = installVirtualFs({
      cwd: "/",
      remote: voiceManifest && voiceManifest.files ? {
        prefix: "/voice",
        baseURL: ENGINE_BASE + "voice/",
        files: voiceManifest.files,
      } : null,
    });
    await Promise.all([loadModels(), loadVoiceAdaptations()]);
  })();
  const [{ instance }] = await Promise.all([wasm, assets]);
  go.run(instance).then(() => self.postMessage({
    type: "error", message: "エンジンが停止しました。ページを再読み込みしてください。",
  }));
  await waitFor(() => globalThis.utauttsWasm && globalThis.utauttsWasm.call, 30000);
  self.postMessage({ type: "ready" });
}

let runtimePromise = null;
let runtimeKicked = false;
function ensureRuntime() {
  if (!runtimePromise) {
    runtimePromise = (async () => {
      const results = await Promise.allSettled([
        globalThis.utauttsOpenJTalk ? null : loadOpenJTalk(),
        globalThis.utauttsWorld ? null : loadWorld(),
      ]);
      for (const result of results)
        if (result.status === "rejected") throw result.reason;
    })().catch(error => {
      runtimePromise = null;
      throw error;
    });
  }
  return runtimePromise;
}

function handleMountFile(path, buffer) {
  virtualFs.mountFile(path, new Uint8Array(buffer));
}

const pendingSyntheses = new Set();

function throwIfCanceled(synthesis) {
  if (synthesis?.canceled) throw new Error("synthesis canceled");
}

function cancelSynthesis(id) {
  for (const synthesis of pendingSyntheses) synthesis.canceled = true;
  globalThis.utauttsWasm?.call("cancelSynthesis", "{}");
  self.postMessage({ type: "callResult", id, response: { ok: true, result: { ok: true } }, files: [] });
}

async function handleCall(id, method, requestJSON, synthesis) {
  if (RUNTIME_METHODS.has(method)) {
    try {
      await ensureRuntime();
    } catch (error) {
      self.postMessage({
        type: "callResult", id,
        response: { ok: false, error: String((error && error.message) || error) },
        files: [],
      });
      return;
    }
  }
  const before = snapshot();
  let response;
  try {
    if (method === "synthesize") {
      throwIfCanceled(synthesis);
      const prepared = JSON.parse(globalThis.utauttsWasm.call("prefetchSources", requestJSON || "{}"));
      if (prepared.ok && Array.isArray(prepared.result)) {
        await virtualFs.prefetchFiles(prepared.result, () => synthesis?.canceled);
      }
      throwIfCanceled(synthesis);
      response = JSON.parse(await globalThis.utauttsWasm.callAsync(method, requestJSON || "{}"));
    } else {
      response = JSON.parse(globalThis.utauttsWasm.call(method, requestJSON || "{}"));
    }
  } catch (error) {
    response = { ok: false, error: String((error && error.message) || error) };
  }
  if (method === "voicebanks" && response && response.ok && response.result) {
    const banks = response.result.voicebanks || [];
    for (const bank of banks) {
      if (bank && bank.image_path) {
        try { virtualFs.readFile(bank.image_path); } catch (error) { /* 画像なしでも一覧を返す。 */ }
      }
    }
  }
  if (method === "synthesize" || method === "prepareVoice") await storeFiles(VOICE_ADAPTATIONS, before);
  const files = changedFiles(before);
  const after = virtualFs.fileVersions();
  const removed = Array.from(before.keys()).filter(path => !after.has(path));
  self.postMessage(
    { type: "callResult", id, response, files, removed },
    files.map((file) => file.bytes)
  );
  // 一覧表示を優先し、辞書とWORLDは後で読み込む。
  if (!runtimeKicked && method === "settings") {
    runtimeKicked = true;
    ensureRuntime().catch((error) => console.error("runtime preload failed", error));
  }
}

let callChain = Promise.resolve();

self.onmessage = (event) => {
  const data = event.data || {};
  try {
    if (data.type === "mountFile") {
      callChain = callChain.then(() => handleMountFile(data.path, data.bytes))
        .catch(error => self.postMessage({ type: "error", message: String(error) }));
    } else if (data.type === "removeFile") {
      callChain = callChain.then(() => {
        if (virtualFs && virtualFs.readFile(data.path)) virtualFs._unlink(data.path);
      }).catch(error => self.postMessage({ type: "error", message: String(error) }));
    } else if (data.type === "call" && data.method === "cancelSynthesis") {
      cancelSynthesis(data.id);
    } else if (data.type === "call") {
      const synthesis = { canceled: false };
      if (data.method === "synthesize") pendingSyntheses.add(synthesis);
      // 非同期のランタイム読み込みを含むため直列化する。
      callChain = callChain
        .then(() => handleCall(data.id, data.method, data.request, synthesis))
        .catch((error) => {
          self.postMessage({
            type: "callResult", id: data.id,
            response: { ok: false, error: String((error && error.message) || error) },
            files: [],
          });
        })
        .finally(() => pendingSyntheses.delete(synthesis));
    }
  } catch (error) {
    const message = String((error && error.message) || error);
    if (data.id !== undefined) {
      self.postMessage({ type: "callResult", id: data.id, response: { ok: false, error: message }, files: [] });
    } else {
      self.postMessage({ type: "error", message });
    }
  }
};

init().catch((error) => {
  self.postMessage({ type: "error", message: String((error && error.message) || error) });
});
