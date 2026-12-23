// 実行前に go run ./cmd/tools/build web -skip-qt で資産を用意する。
"use strict";

const fs = require("fs");
const assert = require("node:assert/strict");
const path = require("path");
const { TextEncoder, TextDecoder } = require("util");

if (!globalThis.TextEncoder) globalThis.TextEncoder = TextEncoder;
if (!globalThis.TextDecoder) globalThis.TextDecoder = TextDecoder;
if (!globalThis.performance) globalThis.performance = require("perf_hooks").performance;
if (!globalThis.crypto) {
  Object.defineProperty(globalThis, "crypto", { value: require("crypto").webcrypto, configurable: true });
}

const WEB = path.resolve(__dirname, "..");
const DIST = path.join(WEB, "dist");
const ROOT = path.resolve(__dirname, "../..");
require(path.join(DIST, "wasm_exec.js"));
const { installVirtualFs } = require(path.join(WEB, "fs-shim.js"));
const { createOpenJTalkBridge } = require(path.join(WEB, "openjtalk-bridge.js"));
const { createWorldBridge } = require(path.join(WEB, "world-bridge.js"));

const VOICE_NAME = process.env.UTAUTTS_TEST_VOICE || testVoiceName();
const VOICE_DIR = path.join(ROOT, "voice", VOICE_NAME);
const VOICE_PATH = "/voice/" + VOICE_NAME;

function testVoiceName() {
  try {
    const entries = fs.readdirSync(path.join(ROOT, "voice"), { withFileTypes: true });
    const directory = entries.find((entry) => entry.isDirectory());
    if (directory) return directory.name;
  } catch (error) {
    // voice/がないときは、音源を置く前提の名前を返す。
  }
  return "テスト音源";
}
const MODEL_DIR = path.join(ROOT, "models");
const DICT_PATH = "/dict";
const OUTPUT_PATH = "/out/utautts.wav";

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

function mountTree(virtualFs, hostDir, guestDir) {
  let count = 0;
  for (const entry of fs.readdirSync(hostDir, { withFileTypes: true })) {
    const host = path.join(hostDir, entry.name);
    const guest = guestDir + "/" + entry.name;
    if (entry.isDirectory()) count += mountTree(virtualFs, host, guest);
    else {
      virtualFs.mountFile(guest, new Uint8Array(fs.readFileSync(host)));
      count++;
    }
  }
  return count;
}

async function loadOpenJTalk() {
  const Module = await require(path.join(DIST, "openjtalk", "utautts-openjtalk.js"))();
  Module.FS.mkdir(DICT_PATH);
  const manifest = JSON.parse(
    fs.readFileSync(path.join(DIST, "openjtalk", "dict-manifest.json"), "utf8").replace(/^\uFEFF/, "")
  );
  for (const name of manifest.files) {
    Module.FS.writeFile(DICT_PATH + "/" + name, new Uint8Array(fs.readFileSync(path.join(DIST, "openjtalk", "dict", name))));
  }
  const bridge = createOpenJTalkBridge(Module);
  bridge.init(DICT_PATH);
  globalThis.utauttsOpenJTalk = bridge;
}

async function loadWorld() {
  const Module = await require(path.join(DIST, "world", "utautts-world.js"))();
  globalThis.utauttsWorld = createWorldBridge(Module);
}

function call(method, request) {
  const raw = globalThis.utauttsWasm.call(method, JSON.stringify(request || {}));
  const parsed = JSON.parse(String(raw));
  if (!parsed || parsed.ok !== true)
    throw new Error(method + ": " + ((parsed && parsed.error) || raw));
  return parsed.result;
}

(async () => {
  const virtualFs = installVirtualFs({ cwd: "/" });
  for (const name of fs.readdirSync(MODEL_DIR).filter(name => /\.(json|safetensors)$/.test(name)))
    virtualFs.mountFile("/models/" + name, new Uint8Array(fs.readFileSync(path.join(MODEL_DIR, name))));
  console.log("voicebank files:", mountTree(virtualFs, VOICE_DIR, VOICE_PATH));

  await loadWorld();
  console.log("world ready");
  await loadOpenJTalk();
  console.log("openjtalk ready");

  const bytes = fs.readFileSync(process.env.UTAUTTS_TEST_WASM_PATH || path.join(DIST, "utautts.wasm"));
  const go = new Go();
  go.env = { TMPDIR: "/tmp", UTAUTTS_WORLD_PROFILE: "/out/profile.jsonl", UTAUTTS_TTS_PROFILE: "1" };
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  go.run(instance);
  await waitFor(() => globalThis.utauttsWasm && globalThis.utauttsWasm.call, 10000);

  const text = process.argv[2] || "こんにちは、今日はいい天気です。";
  const modelID = call("models").models.find(model => (model.kind || "prosody") === "prosody" && model.language === "ja").id;
  const voicebankID = call("voicebanks").voicebanks[0].id;
  const base = {
    text,
    language: "ja",
    method: "waveform-synthesis",
    phonemizer: "ja-kana",
    model_id: modelID,
    voicebank_id: voicebankID,
    tone: "C4",
    intonation_strength: 1,
    apply_pitch: true,
  };

  const candidates = call("prefetchSources", base);
  assert.ok(candidates.length > 0 && candidates.every(name => name.startsWith(VOICE_PATH + "/")));
  await virtualFs.prefetchFiles(candidates);

  const prediction = call("predictProsody", base);
  assert.ok(prediction.reading.length > 0 && prediction.morae.length > 0);
  assert.equal(prediction.prosody_model_applied, true);
  assert.ok(prediction.frame_pitch_cents.length > 0);
  const data = call("synthesize", { ...base, output_path: OUTPUT_PATH });
  assert.equal(data.method, base.method);
  assert.ok(data.reading.length > 0 && data.duration_ms > 0 && data.units.length > 0);
  console.log("synthesize:", data.method, data.reading, data.duration_ms.toFixed(1) + "ms");

  const wav = virtualFs.readFile(OUTPUT_PATH);
  if (!wav) throw new Error("output WAV not found in virtual fs");
  assert.ok(wav.length > 44);
  assert.equal(Buffer.from(wav.subarray(0, 4)).toString("ascii"), "RIFF");
  assert.equal(Buffer.from(wav.subarray(8, 12)).toString("ascii"), "WAVE");
  const outDir = path.join(DIST, "out");
  fs.mkdirSync(outDir, { recursive: true });
  fs.writeFileSync(path.join(outDir, "utautts.wav"), Buffer.from(wav));
  console.log("wav bytes:", wav.length, "->", path.join(outDir, "utautts.wav"));

  const firstMora = prediction.morae.findIndex(mora => !mora.pause);
  assert.ok(firstMora >= 0);
  const editedPath = "/out/utautts-edited.wav";
  const edited = call("synthesize", { ...base, output_path: editedPath, manual_pitch: {
    version: 1, reading: data.reading, mode: "frames", frame_ms: 5,
    frames: [0, 20, 0], points: [{ position: firstMora, cents: 100 }],
  } });
  assert.equal(edited.method, base.method);
  assert.equal(edited.reading, data.reading);
  const editedWav = virtualFs.readFile(editedPath);
  assert.ok(editedWav && editedWav.length > 44);
  assert.notDeepEqual(Buffer.from(editedWav), Buffer.from(wav));
  fs.writeFileSync(path.join(outDir, "utautts-edited.wav"), Buffer.from(editedWav));
  console.log("combined manual pitch:", editedWav.length, "bytes");
  process.exit(0);
})().catch((error) => {
  console.error(error);
  process.exit(1);
});
