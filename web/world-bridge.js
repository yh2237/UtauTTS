"use strict";

function createWorldBridge(Module) {
  const FRAME_MS = 10.0;
  const ERROR_SIZE = 512;
  const shapeFn = Module.cwrap("UtauTTSWorldAnalysisShape", "number", ["number", "number", "number"]);
  const analyzeUnits = Module.cwrap("UtauTTSWorldAnalyzeUnits", "number", [
    "number", "number", "number", "number", "number", "number", "number",
  ]);
  const synthesizeFlat = Module.cwrap("UtauTTSWorldSynthesizeFlat", "number", [
    "number", "number", "number", "number", "number", "number",
    "number", "number", "number", "number", "number",
  ]);
  const hasDsp = typeof Module._UtauTTSDspTCNCreate === "function";
  const tcnCreateFn = hasDsp ? Module.cwrap("UtauTTSDspTCNCreate", "number", [
    "number", "number", "number", "number", "number",
    "number", "number", "number", "number", "number", "number",
    "number", "number", "number", "number", "number", "number",
  ]) : null;
  const tcnRunFn = hasDsp ? Module.cwrap("UtauTTSDspTCNRun", "number", [
    "number", "number", "number", "number", "number",
  ]) : null;
  const resampleFn = hasDsp ? Module.cwrap("UtauTTSDspResample", "number", [
    "number", "number", "number", "number", "number", "number", "number",
  ]) : null;
  const frameTCNCreateFn = typeof Module._UtauTTSDspFrameTCNCreate === "function" ? Module.cwrap("UtauTTSDspFrameTCNCreate", "number", [
    "number", "number", "number", "number", "number",
  ]) : null;
  const frameTCNRunFn = typeof Module._UtauTTSDspFrameTCNRun === "function" ? Module.cwrap("UtauTTSDspFrameTCNRun", "number", [
    "number", "number", "number", "number", "number",
  ]) : null;
  const blocksCreateFn = hasDsp ? Module.cwrap("UtauTTSDspBlocksCreate", "number", ["number", "number", "number", "number", "number"]) : null;
  const blocksRunFn = hasDsp ? Module.cwrap("UtauTTSDspBlocksRun", "number", ["number", "number", "number"]) : null;
  const setThreadsFn = typeof Module._UtauTTSWorldSetThreads === "function" ? Module.cwrap("UtauTTSWorldSetThreads", null, ["number"]) : null;

  const scratch = new Map();
  function ensureBuf(name, bytes) {
    const need = Math.max(8, bytes | 0);
    let slot = scratch.get(name);
    if (!slot || slot.cap < need) {
      if (slot && slot.ptr) Module._free(slot.ptr);
      const cap = Math.max(need, slot ? slot.cap * 2 : 0);
      const ptr = Module._malloc(cap);
      if (!ptr) throw new Error("WORLD WASM out of memory (" + cap + " bytes)");
      slot = { ptr, cap };
      scratch.set(name, slot);
    }
    return slot.ptr;
  }

  function memory() {
    return Module.wasmMemory ? Module.wasmMemory.buffer : Module.HEAPU8.buffer;
  }

  function viewBytes(ptr, byteLen) {
    return new Uint8Array(memory(), ptr, byteLen);
  }

  function int32View(ptr, count) {
    return new Int32Array(memory(), ptr, count);
  }

  function float64View(ptr, count) {
    return new Float64Array(memory(), ptr, count);
  }

  function copyIn(array) {
    if (!array || array.length === 0) return 0;
    const ptr = Module._malloc(array.byteLength);
    viewBytes(ptr, array.byteLength).set(new Uint8Array(array.buffer, array.byteOffset, array.byteLength));
    return ptr;
  }

  function fail(errorPtr) {
    return { ok: false, error: Module.UTF8ToString(errorPtr) || "WORLD failed" };
  }

  const errorPtr = Module._malloc(ERROR_SIZE);
  const shapePtr = Module._malloc(32);

  let pendingAnalyze = null;
  let pendingSynth = null;
  let pendingTCN = null;
  let pendingResample = null;
  let pendingFrameTCN = null;

  return {
    ready: true,
    hasDsp,
    setThreads(n) {
      if (setThreadsFn) setThreadsFn(n | 0);
    },

    prepareAnalyze(countsBytes, sampleRate, frameMS = FRAME_MS) {
      const counts = new Int32Array(countsBytes.slice().buffer);
      const units = [];
      let samples = 0, frames = 0, spectra = 0, fftSize = 0;
      for (let i = 0; i < counts.length; i += 4) {
        const unit = { sampleCount: counts[i], inputCount: counts[i + 1] >= 2 ? counts[i + 1] : 0, first: counts[i + 2], count: counts[i + 3] };
        int32View(shapePtr, 2).set([unit.sampleCount, sampleRate]);
        float64View(shapePtr + 8, 1)[0] = frameMS;
        if (!shapeFn(shapePtr, errorPtr, ERROR_SIZE)) return fail(errorPtr);
        const [frameCount, unitFFTSize] = int32View(shapePtr + 16, 2);
        unit.frames = unit.inputCount || frameCount;
        unit.count = unit.count || unit.frames - unit.first;
        fftSize = unitFFTSize;
        Object.assign(unit, { sample: samples, frame: frames, spectrum: spectra });
        samples += unit.sampleCount;
        frames += unit.frames;
        spectra += unit.count;
        units.push(unit);
      }
      const rowBytes = ((fftSize >> 1) + 1) * 8;
      const unitsPtr = ensureBuf("a_units", units.length * 36);
      const framesPtr = ensureBuf("a_frames", units.length * 4);
      const samplesPtr = ensureBuf("a_samples", samples * 8);
      const inputPtr = ensureBuf("a_input", frames * 8);
      const f0Ptr = ensureBuf("a_f0", frames * 8);
      const spectrumPtr = ensureBuf("a_spec", spectra * rowBytes);
      const apPtr = ensureBuf("a_ap", spectra * rowBytes);
      const unitFrames = int32View(framesPtr, units.length), requests = int32View(unitsPtr, units.length * 9);
      units.forEach((unit, i) => {
        unitFrames[i] = unit.frames;
        requests.set([
          samplesPtr + unit.sample * 8, unit.inputCount ? inputPtr + unit.frame * 8 : 0, f0Ptr + unit.frame * 8,
          spectrumPtr + unit.spectrum * rowBytes, apPtr + unit.spectrum * rowBytes,
          unit.sampleCount, unit.inputCount, unit.first, unit.count,
        ], i * 9);
      });
      pendingAnalyze = { count: units.length, unitsPtr, sampleRate, frameMS, frames, spectrumBytes: spectra * rowBytes, f0Ptr, spectrumPtr, apPtr };
      return {
        ok: true,
        fftSize,
        framesBytes: viewBytes(framesPtr, units.length * 4),
        samplesBytes: viewBytes(samplesPtr, samples * 8),
        inputF0Bytes: viewBytes(inputPtr, frames * 8),
      };
    },

    execAnalyze(d4cThreshold = 0) {
      const p = pendingAnalyze;
      pendingAnalyze = null;
      if (!p) return { ok: false, error: "WORLD analyze not prepared" };
      if (!analyzeUnits(p.unitsPtr, p.count, p.sampleRate, p.frameMS, d4cThreshold, errorPtr, ERROR_SIZE)) return fail(errorPtr);
      return {
        ok: true,
        f0Bytes: viewBytes(p.f0Ptr, p.frames * 8),
        spectrumBytes: viewBytes(p.spectrumPtr, p.spectrumBytes),
        apBytes: viewBytes(p.apPtr, p.spectrumBytes),
      };
    },

    prepareSynthesize(frames, fftSize, sampleRate, frameMS = FRAME_MS) {
      const required = frames < 2 ? 0 : Math.trunc(((frames - 1) * frameMS) / 1000 * sampleRate) + 1;
      if (required <= 0) return { ok: false, error: "invalid synthesis length" };
      const bins = (fftSize >> 1) + 1;
      const f0Ptr = ensureBuf("s_f0", frames * 8);
      const spectrumPtr = ensureBuf("s_spec", frames * bins * 8);
      const apPtr = ensureBuf("s_ap", frames * bins * 8);
      const outputPtr = ensureBuf("s_out", required * 8);
      pendingSynth = { frames, fftSize, sampleRate, frameMS, required, f0Ptr, spectrumPtr, apPtr, outputPtr };
      return {
        ok: true,
        required,
        f0Bytes: viewBytes(f0Ptr, frames * 8),
        spectrumBytes: viewBytes(spectrumPtr, frames * bins * 8),
        apBytes: viewBytes(apPtr, frames * bins * 8),
      };
    },

    execSynthesize() {
      const p = pendingSynth;
      pendingSynth = null;
      if (!p) return { ok: false, error: "WORLD synthesize not prepared" };
      const ok = synthesizeFlat(
        p.f0Ptr, p.frames, p.spectrumPtr, p.apPtr, p.fftSize, p.frameMS, p.sampleRate,
        p.outputPtr, p.required, errorPtr, ERROR_SIZE
      );
      if (!ok) return fail(errorPtr);
      return {
        ok: true,
        length: p.required,
        samplesBytes: viewBytes(p.outputPtr, p.required * 8),
      };
    },

    tcnCreate(hidden, inputs, kernel, dilations, inW, inB, blockW, blockB, normG, normB, out1Dim, out1W, out1B, out2Dim, out2W, out2B) {
      if (!tcnCreateFn) return 0;
      const numBlocks = dilations.length;
      const dilPtr = copyIn(Int32Array.from(dilations));
      const inWPtr = copyIn(inW);
      const inBPtr = copyIn(inB);
      const blkWPtr = copyIn(blockW);
      const blkBPtr = copyIn(blockB);
      const ngPtr = copyIn(normG);
      const nbPtr = copyIn(normB);
      const o1WPtr = copyIn(out1W);
      const o1BPtr = copyIn(out1B);
      const o2WPtr = out2Dim > 0 ? copyIn(out2W) : 0;
      const o2BPtr = out2Dim > 0 ? copyIn(out2B) : 0;
      try {
        return tcnCreateFn(
          hidden, inputs, kernel, numBlocks, dilPtr,
          inWPtr, inBPtr, blkWPtr, blkBPtr, ngPtr, nbPtr,
          out1Dim, o1WPtr, o1BPtr, out2Dim, o2WPtr, o2BPtr
        );
      } finally {
        for (const ptr of [dilPtr, inWPtr, inBPtr, blkWPtr, blkBPtr, ngPtr, nbPtr, o1WPtr, o1BPtr, o2WPtr, o2BPtr]) {
          if (ptr) Module._free(ptr);
        }
      }
    },

    prepareTCNRun(handle, frames, inputs, out1Dim, out2Dim) {
      if (!tcnRunFn) return { ok: false };
      const xPtr = ensureBuf("tcn_x", frames * inputs * 4);
      const o1Ptr = ensureBuf("tcn_o1", frames * out1Dim * 4);
      const o2Ptr = out2Dim > 0 ? ensureBuf("tcn_o2", frames * out2Dim * 4) : 0;
      pendingTCN = { handle, frames, out1Dim, out2Dim, xPtr, o1Ptr, o2Ptr };
      return { ok: true, xBytes: viewBytes(xPtr, frames * inputs * 4) };
    },

    execTCNRun() {
      const p = pendingTCN;
      pendingTCN = null;
      if (!p || !tcnRunFn) return { ok: false };
      const ok = tcnRunFn(p.handle, p.frames, p.xPtr, p.o1Ptr, p.o2Ptr);
      if (!ok) return { ok: false };
      return {
        ok: true,
        out1Bytes: viewBytes(p.o1Ptr, p.frames * p.out1Dim * 4),
        out2Bytes: p.out2Dim > 0 ? viewBytes(p.o2Ptr, p.frames * p.out2Dim * 4) : null,
      };
    },

    prepareResample(frames, bins) {
      if (!resampleFn) return { ok: false };
      const matBytes = frames * bins * 8;
      const inSpecPtr = ensureBuf("r_in_spec", matBytes);
      const inApPtr = ensureBuf("r_in_ap", matBytes);
      const posPtr = ensureBuf("r_pos", frames * 8);
      const outSpecPtr = ensureBuf("r_out_spec", matBytes);
      const outApPtr = ensureBuf("r_out_ap", matBytes);
      pendingResample = { frames, bins, matBytes, inSpecPtr, inApPtr, posPtr, outSpecPtr, outApPtr };
      return {
        ok: true,
        inSpecBytes: viewBytes(inSpecPtr, matBytes),
        inApBytes: viewBytes(inApPtr, matBytes),
        posBytes: viewBytes(posPtr, frames * 8),
      };
    },

    execResample() {
      const p = pendingResample;
      pendingResample = null;
      if (!p || !resampleFn) return { ok: false };
      const ok = resampleFn(p.frames, p.bins, p.inSpecPtr, p.inApPtr, p.posPtr, p.outSpecPtr, p.outApPtr);
      if (!ok) return { ok: false };
      return {
        ok: true,
        outSpecBytes: viewBytes(p.outSpecPtr, p.matBytes),
        outApBytes: viewBytes(p.outApPtr, p.matBytes),
      };
    },

    frameTCNCreate(hiddens, dilations, weights, biases) {
      if (!frameTCNCreateFn) return 0;
      const hPtr = copyIn(hiddens);
      const dPtr = copyIn(dilations);
      const wPtr = copyIn(weights);
      const bPtr = copyIn(biases);
      try {
        return frameTCNCreateFn(hiddens.length, hPtr, dPtr, wPtr, bPtr);
      } finally {
        for (const ptr of [hPtr, dPtr, wPtr, bPtr]) if (ptr) Module._free(ptr);
      }
    },

    prepareFrameTCNRun(handle, frames, hidden) {
      if (!frameTCNRunFn) return { ok: false };
      const bytes = frames * hidden * 8;
      const inPtr = ensureBuf("ftcn_in", bytes);
      const outPtr = ensureBuf("ftcn_out", bytes);
      pendingFrameTCN = { handle, frames, hidden, bytes, inPtr, outPtr };
      return { ok: true, inBytes: viewBytes(inPtr, bytes) };
    },

    execFrameTCNRun() {
      const p = pendingFrameTCN;
      pendingFrameTCN = null;
      if (!p || !frameTCNRunFn) return { ok: false };
      const ok = frameTCNRunFn(p.handle, p.frames, p.hidden, p.inPtr, p.outPtr);
      if (!ok) return { ok: false };
      return { ok: true, outBytes: viewBytes(p.outPtr, p.bytes) };
    },

    blocksCreate(width, taps, dilations, weights) {
      if (!blocksCreateFn) return 0;
      const dilationsPtr = copyIn(Int32Array.from(dilations)), weightsPtr = copyIn(weights);
      try {
        return blocksCreateFn(width, taps, dilations.length, dilationsPtr, weightsPtr);
      } finally {
        Module._free(dilationsPtr);
        Module._free(weightsPtr);
      }
    },

    prepareBlocksRun(values) {
      return viewBytes(ensureBuf("blocks", values * 4), values * 4);
    },

    execBlocksRun(handle, frames, values) {
      const ptr = ensureBuf("blocks", values * 4);
      return blocksRunFn(handle, frames, ptr) ? viewBytes(ptr, values * 4) : null;
    },

    synthesize(f0, spectrum, aperiodicity, frames, fftSize, sampleRate, frameMS = FRAME_MS) {
      const prep = this.prepareSynthesize(frames, fftSize, sampleRate, frameMS);
      if (!prep.ok) return prep;
      float64View(prep.f0Bytes.byteOffset, f0.length).set(f0);
      float64View(prep.spectrumBytes.byteOffset, spectrum.length).set(spectrum);
      float64View(prep.apBytes.byteOffset, aperiodicity.length).set(aperiodicity);
      const res = this.execSynthesize();
      if (!res.ok) return res;
      return {
        ok: true,
        samples: float64View(res.samplesBytes.byteOffset, res.length).slice(),
      };
    },
  };
}

if (typeof module === "object" && module.exports) {
  module.exports = { createWorldBridge };
}
