"use strict";

function createWorldBridge(Module) {
  const FRAME_MS = 10.0;
  const ERROR_SIZE = 512;
  const shapeFn = Module.cwrap("UtauTTSWorldAnalysisShape", "number", ["number", "number", "number"]);
  const analyzeFlat = Module.cwrap("UtauTTSWorldAnalyzeD4CFlat", "number", [
    "number", "number", "number", "number", "number", "number", "number",
    "number", "number", "number", "number", "number",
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

  function viewBytes(ptr, byteLen) {
    return Module.HEAPU8.subarray(ptr, ptr + byteLen);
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

    prepareAnalyze(sampleCount, sampleRate, inputF0Count, frameMS = FRAME_MS) {
      Module.HEAP32[shapePtr >> 2] = sampleCount;
      Module.HEAP32[(shapePtr >> 2) + 1] = sampleRate;
      Module.HEAPF64[(shapePtr >> 3) + 1] = frameMS;
      if (!shapeFn(shapePtr, errorPtr, ERROR_SIZE)) return fail(errorPtr);
      let frames = Module.HEAP32[(shapePtr >> 2) + 4];
      const fftSize = Module.HEAP32[(shapePtr >> 2) + 5];
      const bins = (fftSize >> 1) + 1;
      const useInput = inputF0Count >= 2;
      if (useInput) frames = inputF0Count;

      const samplesPtr = ensureBuf("a_samples", sampleCount * 8);
      const inputPtr = useInput ? ensureBuf("a_input", inputF0Count * 8) : 0;
      const f0Ptr = ensureBuf("a_f0", frames * 8);
      const spectrumPtr = ensureBuf("a_spec", frames * bins * 8);
      const apPtr = ensureBuf("a_ap", frames * bins * 8);
      pendingAnalyze = {
        sampleCount, sampleRate, inputF0Count: useInput ? inputF0Count : 0, frameMS,
        frames, fftSize, bins, samplesPtr, inputPtr, f0Ptr, spectrumPtr, apPtr,
      };
      return {
        ok: true,
        frames,
        fftSize,
        samplesBytes: viewBytes(samplesPtr, sampleCount * 8),
        inputF0Bytes: useInput ? viewBytes(inputPtr, inputF0Count * 8) : null,
      };
    },

    execAnalyze(d4cThreshold = 0) {
      const p = pendingAnalyze;
      pendingAnalyze = null;
      if (!p) return { ok: false, error: "WORLD analyze not prepared" };
      const ok = analyzeFlat(
        p.samplesPtr, p.sampleCount, p.sampleRate, p.frameMS,
        p.inputPtr, p.inputF0Count, d4cThreshold,
        p.f0Ptr, p.spectrumPtr, p.apPtr, errorPtr, ERROR_SIZE
      );
      if (!ok) return fail(errorPtr);
      return {
        ok: true,
        frames: p.frames,
        fftSize: p.fftSize,
        f0Bytes: viewBytes(p.f0Ptr, p.frames * 8),
        spectrumBytes: viewBytes(p.spectrumPtr, p.frames * p.bins * 8),
        apBytes: viewBytes(p.apPtr, p.frames * p.bins * 8),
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
      const allocCopy = (arr, isInt) => {
        if (!arr || arr.length === 0) return 0;
        const ptr = Module._malloc(arr.byteLength);
        if (isInt) Module.HEAP32.set(arr, ptr >> 2);
        else Module.HEAPU8.set(new Uint8Array(arr.buffer, arr.byteOffset, arr.byteLength), ptr);
        return ptr;
      };
      const dilPtr = allocCopy(Int32Array.from(dilations), true);
      const inWPtr = allocCopy(inW, false);
      const inBPtr = allocCopy(inB, false);
      const blkWPtr = allocCopy(blockW, false);
      const blkBPtr = allocCopy(blockB, false);
      const ngPtr = allocCopy(normG, false);
      const nbPtr = allocCopy(normB, false);
      const o1WPtr = allocCopy(out1W, false);
      const o1BPtr = allocCopy(out1B, false);
      const o2WPtr = out2Dim > 0 ? allocCopy(out2W, false) : 0;
      const o2BPtr = out2Dim > 0 ? allocCopy(out2B, false) : 0;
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
      const allocCopy = (arr, isInt) => {
        if (!arr || arr.length === 0) return 0;
        const ptr = Module._malloc(arr.byteLength);
        if (isInt) Module.HEAP32.set(arr, ptr >> 2);
        else Module.HEAPU8.set(new Uint8Array(arr.buffer, arr.byteOffset, arr.byteLength), ptr);
        return ptr;
      };
      const hPtr = allocCopy(hiddens, true);
      const dPtr = allocCopy(dilations, true);
      const wPtr = allocCopy(weights, false);
      const bPtr = allocCopy(biases, false);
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

    analyze(samples, sampleRate, inputF0, frameMS = FRAME_MS, d4cThreshold = 0) {
      const useInput = inputF0 && inputF0.length >= 2;
      const prep = this.prepareAnalyze(samples.length, sampleRate, useInput ? inputF0.length : 0, frameMS);
      if (!prep.ok) return prep;
      Module.HEAPF64.set(samples, prep.samplesBytes.byteOffset >> 3);
      if (useInput) Module.HEAPF64.set(inputF0, prep.inputF0Bytes.byteOffset >> 3);
      const res = this.execAnalyze(d4cThreshold);
      if (!res.ok) return res;
      const bins = (res.fftSize >> 1) + 1;
      return {
        ok: true,
        frames: res.frames,
        fftSize: res.fftSize,
        f0: Module.HEAPF64.slice(res.f0Bytes.byteOffset >> 3, (res.f0Bytes.byteOffset >> 3) + res.frames),
        spectrum: Module.HEAPF64.slice(res.spectrumBytes.byteOffset >> 3, (res.spectrumBytes.byteOffset >> 3) + res.frames * bins),
        aperiodicity: Module.HEAPF64.slice(res.apBytes.byteOffset >> 3, (res.apBytes.byteOffset >> 3) + res.frames * bins),
      };
    },

    synthesize(f0, spectrum, aperiodicity, frames, fftSize, sampleRate, frameMS = FRAME_MS) {
      const prep = this.prepareSynthesize(frames, fftSize, sampleRate, frameMS);
      if (!prep.ok) return prep;
      Module.HEAPF64.set(f0, prep.f0Bytes.byteOffset >> 3);
      Module.HEAPF64.set(spectrum, prep.spectrumBytes.byteOffset >> 3);
      Module.HEAPF64.set(aperiodicity, prep.apBytes.byteOffset >> 3);
      const res = this.execSynthesize();
      if (!res.ok) return res;
      return {
        ok: true,
        samples: Module.HEAPF64.slice(res.samplesBytes.byteOffset >> 3, (res.samplesBytes.byteOffset >> 3) + res.length),
      };
    },
  };
}

if (typeof module === "object" && module.exports) {
  module.exports = { createWorldBridge };
}
