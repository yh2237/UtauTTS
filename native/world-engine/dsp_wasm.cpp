#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <memory>
#include <vector>

#ifdef __EMSCRIPTEN_PTHREADS__
#include <system_error>
#include <thread>
#include "world/common.h"
#endif

#ifdef __wasm_simd128__
#include <wasm_simd128.h>
#endif

namespace {

constexpr double kInvSqrt2 = 0.70710678118654752440084436210485;

// Pack row-major [out, in] weights into [ceil(out/4), in, 4] for contiguous 4-wide output SIMD.
std::vector<float> packWeights4(const float* w, int out, int in) {
  const int blocks = (out + 3) / 4;
  std::vector<float> packed(static_cast<size_t>(blocks) * static_cast<size_t>(in) * 4, 0.0f);
  for (int ob = 0; ob < blocks; ++ob) {
    const int o0 = ob * 4;
    float* dst = packed.data() + static_cast<size_t>(ob) * static_cast<size_t>(in) * 4;
    for (int i = 0; i < in; ++i) {
      for (int c = 0; c < 4; ++c) {
        const int o = o0 + c;
        dst[i * 4 + c] = (o < out) ? w[static_cast<size_t>(o) * in + i] : 0.0f;
      }
    }
  }
  return packed;
}

// Compute Y[t, o] += sum_i X[t, i] * W_packed[o, i] for t in [0, count),
// where X has stride in_dim and Y has stride out_dim.
// If init_bias != nullptr, initializes Y[t, o] = init_bias[o] before accumulating.
void matmulAccumPackedSlice(const float* x, int in_dim, const float* w_packed,
                            const float* init_bias, float* y, int out_dim, int count) {
  const int out_blocks = (out_dim + 3) / 4;
#ifdef __wasm_simd128__
  int t = 0;
  for (; t + 4 <= count; t += 4) {
    const float* x0 = x + static_cast<size_t>(t) * in_dim;
    const float* x1 = x0 + in_dim;
    const float* x2 = x1 + in_dim;
    const float* x3 = x2 + in_dim;
    float* y0 = y + static_cast<size_t>(t) * out_dim;
    float* y1 = y0 + out_dim;
    float* y2 = y1 + out_dim;
    float* y3 = y2 + out_dim;

    int ob = 0;
    for (; ob + 2 <= out_blocks && (ob + 2) * 4 <= out_dim; ob += 2) {
      const int o = ob * 4;
      v128_t a00, a01, a10, a11, a20, a21, a30, a31;
      if (init_bias) {
        a00 = a10 = a20 = a30 = wasm_v128_load(init_bias + o);
        a01 = a11 = a21 = a31 = wasm_v128_load(init_bias + o + 4);
      } else {
        a00 = wasm_v128_load(y0 + o);
        a01 = wasm_v128_load(y0 + o + 4);
        a10 = wasm_v128_load(y1 + o);
        a11 = wasm_v128_load(y1 + o + 4);
        a20 = wasm_v128_load(y2 + o);
        a21 = wasm_v128_load(y2 + o + 4);
        a30 = wasm_v128_load(y3 + o);
        a31 = wasm_v128_load(y3 + o + 4);
      }
      const float* wp0 = w_packed + static_cast<size_t>(ob) * static_cast<size_t>(in_dim) * 4;
      const float* wp1 = wp0 + static_cast<size_t>(in_dim) * 4;
      for (int i = 0; i < in_dim; ++i) {
        const v128_t w0 = wasm_v128_load(wp0 + i * 4);
        const v128_t w1 = wasm_v128_load(wp1 + i * 4);
        const v128_t v0 = wasm_v128_load32_splat(x0 + i);
        const v128_t v1 = wasm_v128_load32_splat(x1 + i);
        const v128_t v2 = wasm_v128_load32_splat(x2 + i);
        const v128_t v3 = wasm_v128_load32_splat(x3 + i);
        a00 = wasm_f32x4_add(a00, wasm_f32x4_mul(w0, v0));
        a01 = wasm_f32x4_add(a01, wasm_f32x4_mul(w1, v0));
        a10 = wasm_f32x4_add(a10, wasm_f32x4_mul(w0, v1));
        a11 = wasm_f32x4_add(a11, wasm_f32x4_mul(w1, v1));
        a20 = wasm_f32x4_add(a20, wasm_f32x4_mul(w0, v2));
        a21 = wasm_f32x4_add(a21, wasm_f32x4_mul(w1, v2));
        a30 = wasm_f32x4_add(a30, wasm_f32x4_mul(w0, v3));
        a31 = wasm_f32x4_add(a31, wasm_f32x4_mul(w1, v3));
      }
      wasm_v128_store(y0 + o, a00);
      wasm_v128_store(y0 + o + 4, a01);
      wasm_v128_store(y1 + o, a10);
      wasm_v128_store(y1 + o + 4, a11);
      wasm_v128_store(y2 + o, a20);
      wasm_v128_store(y2 + o + 4, a21);
      wasm_v128_store(y3 + o, a30);
      wasm_v128_store(y3 + o + 4, a31);
    }
    for (; ob < out_blocks; ++ob) {
      const int o = ob * 4;
      const int rem = std::min(4, out_dim - o);
      alignas(16) float b0[4] = {}, b1[4] = {}, b2[4] = {}, b3[4] = {};
      if (init_bias) {
        for (int c = 0; c < rem; ++c) b0[c] = b1[c] = b2[c] = b3[c] = init_bias[o + c];
      } else {
        for (int c = 0; c < rem; ++c) {
          b0[c] = y0[o + c];
          b1[c] = y1[o + c];
          b2[c] = y2[o + c];
          b3[c] = y3[o + c];
        }
      }
      v128_t a0 = wasm_v128_load(b0);
      v128_t a1 = wasm_v128_load(b1);
      v128_t a2 = wasm_v128_load(b2);
      v128_t a3 = wasm_v128_load(b3);
      const float* wp = w_packed + static_cast<size_t>(ob) * static_cast<size_t>(in_dim) * 4;
      for (int i = 0; i < in_dim; ++i) {
        const v128_t w = wasm_v128_load(wp + i * 4);
        a0 = wasm_f32x4_add(a0, wasm_f32x4_mul(w, wasm_v128_load32_splat(x0 + i)));
        a1 = wasm_f32x4_add(a1, wasm_f32x4_mul(w, wasm_v128_load32_splat(x1 + i)));
        a2 = wasm_f32x4_add(a2, wasm_f32x4_mul(w, wasm_v128_load32_splat(x2 + i)));
        a3 = wasm_f32x4_add(a3, wasm_f32x4_mul(w, wasm_v128_load32_splat(x3 + i)));
      }
      if (rem == 4) {
        wasm_v128_store(y0 + o, a0);
        wasm_v128_store(y1 + o, a1);
        wasm_v128_store(y2 + o, a2);
        wasm_v128_store(y3 + o, a3);
      } else {
        wasm_v128_store(b0, a0);
        wasm_v128_store(b1, a1);
        wasm_v128_store(b2, a2);
        wasm_v128_store(b3, a3);
        for (int c = 0; c < rem; ++c) {
          y0[o + c] = b0[c];
          y1[o + c] = b1[c];
          y2[o + c] = b2[c];
          y3[o + c] = b3[c];
        }
      }
    }
  }
  for (; t < count; ++t) {
    const float* x0 = x + static_cast<size_t>(t) * in_dim;
    float* y0 = y + static_cast<size_t>(t) * out_dim;
    for (int ob = 0; ob < out_blocks; ++ob) {
      const int o = ob * 4;
      const int rem = std::min(4, out_dim - o);
      alignas(16) float buf[4] = {};
      if (init_bias) {
        for (int c = 0; c < rem; ++c) buf[c] = init_bias[o + c];
      } else {
        for (int c = 0; c < rem; ++c) buf[c] = y0[o + c];
      }
      v128_t acc = wasm_v128_load(buf);
      const float* wp = w_packed + static_cast<size_t>(ob) * static_cast<size_t>(in_dim) * 4;
      for (int i = 0; i < in_dim; ++i) {
        acc = wasm_f32x4_add(acc, wasm_f32x4_mul(wasm_v128_load(wp + i * 4), wasm_v128_load32_splat(x0 + i)));
      }
      if (rem == 4) {
        wasm_v128_store(y0 + o, acc);
      } else {
        wasm_v128_store(buf, acc);
        for (int c = 0; c < rem; ++c) y0[o + c] = buf[c];
      }
    }
  }
#else
  for (int t = 0; t < count; ++t) {
    const float* x0 = x + static_cast<size_t>(t) * in_dim;
    float* y0 = y + static_cast<size_t>(t) * out_dim;
    for (int ob = 0; ob < out_blocks; ++ob) {
      const int o = ob * 4;
      const int rem = std::min(4, out_dim - o);
      float acc[4] = {};
      if (init_bias) {
        for (int c = 0; c < rem; ++c) acc[c] = init_bias[o + c];
      } else {
        for (int c = 0; c < rem; ++c) acc[c] = y0[o + c];
      }
      const float* wp = w_packed + static_cast<size_t>(ob) * static_cast<size_t>(in_dim) * 4;
      for (int i = 0; i < in_dim; ++i) {
        const float xv = x0[i];
        const float* w = wp + i * 4;
        acc[0] += w[0] * xv;
        acc[1] += w[1] * xv;
        acc[2] += w[2] * xv;
        acc[3] += w[3] * xv;
      }
      for (int c = 0; c < rem; ++c) y0[o + c] = acc[c];
    }
  }
#endif
}

void matmulAccumPacked(const float* x, int in_dim, const float* w_packed,
                       const float* init_bias, float* y, int out_dim, int count) {
#ifdef __EMSCRIPTEN_PTHREADS__
  int threads = WorldMaxThreads();
  if (threads <= 0) threads = 4;
  threads = std::min(threads, count / 128);
  if (threads > 1 && static_cast<int64_t>(count) * in_dim * out_dim >= 2000000) {
    const int chunk = ((count + threads - 1) / threads + 3) & ~3;
    std::vector<std::thread> helpers;
    helpers.reserve(static_cast<size_t>(threads - 1));
    int start = chunk;
    try {
      while (start < count) {
        const int s = start;
        const int n = std::min(chunk, count - s);
        helpers.emplace_back([=]() {
          matmulAccumPackedSlice(x + static_cast<size_t>(s) * in_dim, in_dim,
                                 w_packed, init_bias,
                                 y + static_cast<size_t>(s) * out_dim, out_dim, n);
        });
        start += chunk;
      }
    } catch (const std::system_error&) {
      matmulAccumPackedSlice(x + static_cast<size_t>(start) * in_dim, in_dim,
                             w_packed, init_bias,
                             y + static_cast<size_t>(start) * out_dim, out_dim, count - start);
    }
    matmulAccumPackedSlice(x, in_dim, w_packed, init_bias, y, out_dim, std::min(chunk, count));
    for (std::thread& h : helpers) h.join();
    return;
  }
#endif
  matmulAccumPackedSlice(x, in_dim, w_packed, init_bias, y, out_dim, count);
}

struct TCNBlock {
  int dilation;
  std::vector<std::vector<float>> taps;  // [kernel][packed(hidden, hidden)]
  std::vector<float> bias;
  std::vector<float> norm_g;
  std::vector<float> norm_b;
};

struct TCNModel {
  int hidden;
  int inputs;
  int kernel;
  int out1_dim;
  int out2_dim;
  std::vector<float> in_w;
  std::vector<float> in_b;
  std::vector<TCNBlock> blocks;
  std::vector<float> out1_w;
  std::vector<float> out1_b;
  std::vector<float> out2_w;
  std::vector<float> out2_b;
  std::vector<float> h_buf;
  std::vector<float> y_buf;
};

std::vector<std::unique_ptr<TCNModel>> g_tcn_models;

struct FrameTCNLayer {
  int hidden;
  int dilation;
  std::vector<float> w0, w1, w2;  // packed(hidden, hidden) for kernels 0, 1, 2
  std::vector<float> bias;
};

struct FrameTCNModel {
  std::vector<FrameTCNLayer> layers;
  std::vector<float> buf_a;
  std::vector<float> buf_b;
};

std::vector<std::unique_ptr<FrameTCNModel>> g_frame_tcn_models;

inline float gelu_f32(float v) {
  const double x = static_cast<double>(v);
  return static_cast<float>(0.5 * x * (1.0 + std::erf(x * kInvSqrt2)));
}

void layerNormGeluResidual(float* h, float* y, int frames, int hidden,
                           const float* gamma, const float* beta) {
  for (int t = 0; t < frames; ++t) {
    float* row = y + static_cast<size_t>(t) * hidden;
    float* dst = h + static_cast<size_t>(t) * hidden;
    double mean = 0.0;
    for (int c = 0; c < hidden; ++c) mean += static_cast<double>(row[c]);
    mean /= static_cast<double>(hidden);
    double var = 0.0;
    for (int c = 0; c < hidden; ++c) {
      const double d = static_cast<double>(row[c]) - mean;
      var += d * d;
    }
    var /= static_cast<double>(hidden);
    const double scale = 1.0 / std::sqrt(var + 1e-5);
    for (int c = 0; c < hidden; ++c) {
      const float norm = static_cast<float>((static_cast<double>(row[c]) - mean) * scale) * gamma[c] + beta[c];
      dst[c] += gelu_f32(norm);
    }
  }
}

}  // namespace

extern "C" {

int UtauTTSDspTCNCreate(int hidden, int inputs, int kernel, int num_blocks,
                        const int* dilations,
                        const float* in_w, const float* in_b,
                        const float* block_w, const float* block_b,
                        const float* norm_g, const float* norm_b,
                        int out1_dim, const float* out1_w, const float* out1_b,
                        int out2_dim, const float* out2_w, const float* out2_b) {
  if (hidden <= 0 || inputs <= 0 || kernel <= 0 || num_blocks < 0 ||
      !in_w || !in_b || out1_dim <= 0 || !out1_w || !out1_b) {
    return 0;
  }
  auto model = std::make_unique<TCNModel>();
  model->hidden = hidden;
  model->inputs = inputs;
  model->kernel = kernel;
  model->out1_dim = out1_dim;
  model->out2_dim = out2_dim;
  model->in_w = packWeights4(in_w, hidden, inputs);
  model->in_b.assign(in_b, in_b + hidden);

  const size_t tap_size = static_cast<size_t>(hidden) * static_cast<size_t>(hidden);
  const size_t block_stride = static_cast<size_t>(kernel) * tap_size;
  model->blocks.resize(static_cast<size_t>(num_blocks));
  for (int b = 0; b < num_blocks; ++b) {
    TCNBlock& blk = model->blocks[static_cast<size_t>(b)];
    blk.dilation = dilations[b];
    blk.taps.resize(static_cast<size_t>(kernel));
    const float* bw = block_w + static_cast<size_t>(b) * block_stride;
    for (int k = 0; k < kernel; ++k) {
      blk.taps[static_cast<size_t>(k)] = packWeights4(bw + static_cast<size_t>(k) * tap_size, hidden, hidden);
    }
    blk.bias.assign(block_b + static_cast<size_t>(b) * hidden,
                    block_b + static_cast<size_t>(b + 1) * hidden);
    blk.norm_g.assign(norm_g + static_cast<size_t>(b) * hidden,
                      norm_g + static_cast<size_t>(b + 1) * hidden);
    blk.norm_b.assign(norm_b + static_cast<size_t>(b) * hidden,
                      norm_b + static_cast<size_t>(b + 1) * hidden);
  }

  model->out1_w = packWeights4(out1_w, out1_dim, hidden);
  model->out1_b.assign(out1_b, out1_b + out1_dim);
  if (out2_dim > 0 && out2_w && out2_b) {
    model->out2_w = packWeights4(out2_w, out2_dim, hidden);
    model->out2_b.assign(out2_b, out2_b + out2_dim);
  }

  g_tcn_models.push_back(std::move(model));
  return static_cast<int>(g_tcn_models.size());
}

int UtauTTSDspTCNRun(int handle, int frames, const float* x, float* out1, float* out2) {
  if (handle <= 0 || static_cast<size_t>(handle) > g_tcn_models.size() || frames <= 0 || !x || !out1) {
    return 0;
  }
  TCNModel& m = *g_tcn_models[static_cast<size_t>(handle - 1)];
  const size_t total = static_cast<size_t>(frames) * static_cast<size_t>(m.hidden);
  if (m.h_buf.size() < total) {
    m.h_buf.resize(total);
    m.y_buf.resize(total);
  }
  float* h = m.h_buf.data();
  float* y = m.y_buf.data();

  matmulAccumPacked(x, m.inputs, m.in_w.data(), m.in_b.data(), h, m.hidden, frames);

  const int half = m.kernel / 2;
  for (const TCNBlock& blk : m.blocks) {
    for (int t = 0; t < frames; ++t) {
      std::memcpy(y + static_cast<size_t>(t) * m.hidden, blk.bias.data(),
                  static_cast<size_t>(m.hidden) * sizeof(float));
    }
    for (int k = 0; k < m.kernel; ++k) {
      const int offset = (k - half) * blk.dilation;
      const int t_start = std::max(0, -offset);
      const int t_end = std::min(frames, frames - offset);
      if (t_start >= t_end) continue;
      matmulAccumPacked(
          h + static_cast<size_t>(t_start + offset) * m.hidden, m.hidden,
          blk.taps[static_cast<size_t>(k)].data(), nullptr,
          y + static_cast<size_t>(t_start) * m.hidden, m.hidden,
          t_end - t_start);
    }
    layerNormGeluResidual(h, y, frames, m.hidden, blk.norm_g.data(), blk.norm_b.data());
  }

  matmulAccumPacked(h, m.hidden, m.out1_w.data(), m.out1_b.data(), out1, m.out1_dim, frames);
  if (m.out2_dim > 0 && out2) {
    matmulAccumPacked(h, m.hidden, m.out2_w.data(), m.out2_b.data(), out2, m.out2_dim, frames);
  }
  return 1;
}

int UtauTTSDspResample(int frames, int bins,
                       const double* in_spec, const double* in_ap,
                       const double* positions,
                       double* out_spec, double* out_ap) {
  if (frames <= 0 || bins <= 0 || !in_spec || !in_ap || !positions || !out_spec || !out_ap) {
    return 0;
  }
  std::vector<double> log_rows0(static_cast<size_t>(bins) * 2);
  std::vector<double> log_rows1(static_cast<size_t>(bins) * 2);
  double* log_rows[2] = {log_rows0.data(), log_rows1.data()};
  int row_frames[2] = {-1, -1};

  auto load = [&](int frame, int keep) -> int {
    if (row_frames[0] == frame) return 0;
    if (row_frames[1] == frame) return 1;
    const int slot = (keep == 0) ? 1 : 0;
    row_frames[slot] = frame;
    const double* sp = in_spec + static_cast<size_t>(frame) * bins;
    const double* ap = in_ap + static_cast<size_t>(frame) * bins;
    double* dst_sp = log_rows[slot];
    double* dst_ap = dst_sp + bins;
    for (int b = 0; b < bins; ++b) {
      dst_sp[b] = std::log(sp[b] > 1e-16 ? sp[b] : 1e-16);
      dst_ap[b] = std::log(ap[b] > 1e-16 ? ap[b] : 1e-16);
    }
    return slot;
  };

  for (int t = 0; t < frames; ++t) {
    const double pos = positions[t];
    int left = static_cast<int>(std::floor(pos));
    if (left < 0) left = 0;
    if (left >= frames) left = frames - 1;
    const int right = (left + 1 < frames) ? (left + 1) : (frames - 1);
    const double w = pos - static_cast<double>(left);
    double* dst_sp = out_spec + static_cast<size_t>(t) * bins;
    double* dst_ap = out_ap + static_cast<size_t>(t) * bins;

    if (w == 0.0 || left == right) {
      const double* sp = in_spec + static_cast<size_t>(left) * bins;
      const double* ap = in_ap + static_cast<size_t>(left) * bins;
      for (int b = 0; b < bins; ++b) {
        dst_sp[b] = sp[b] > 1e-16 ? sp[b] : 1e-16;
        const double v = ap[b] > 1e-16 ? ap[b] : 1e-16;
        dst_ap[b] = v < 1.0 ? v : 1.0;
      }
      continue;
    }

    int keep = -1;
    if (row_frames[0] == right) keep = 0;
    else if (row_frames[1] == right) keep = 1;
    const int left_slot = load(left, keep);
    const int right_slot = load(right, left_slot);
    const double* a_sp = log_rows[left_slot];
    const double* a_ap = a_sp + bins;
    const double* b_sp = log_rows[right_slot];
    const double* b_ap = b_sp + bins;
    const double one_minus_w = 1.0 - w;
    for (int b = 0; b < bins; ++b) {
      dst_sp[b] = std::exp(a_sp[b] * one_minus_w + b_sp[b] * w);
      const double ap_val = std::exp(a_ap[b] * one_minus_w + b_ap[b] * w);
      dst_ap[b] = ap_val < 1.0 ? ap_val : 1.0;
    }
  }
  return 1;
}

int UtauTTSDspFrameTCNCreate(int num_layers, const int* hiddens, const int* dilations,
                             const float* weights, const float* biases) {
  if (num_layers <= 0 || !hiddens || !dilations || !weights || !biases) {
    return 0;
  }
  auto model = std::make_unique<FrameTCNModel>();
  model->layers.resize(static_cast<size_t>(num_layers));
  size_t w_off = 0;
  size_t b_off = 0;
  for (int l = 0; l < num_layers; ++l) {
    FrameTCNLayer& layer = model->layers[static_cast<size_t>(l)];
    const int h = hiddens[l];
    layer.hidden = h;
    layer.dilation = dilations[l];
    // Input layout per layer: [out, in, 3]. Split into 3 separate [out, in] matrices.
    std::vector<float> m0(static_cast<size_t>(h) * h);
    std::vector<float> m1(static_cast<size_t>(h) * h);
    std::vector<float> m2(static_cast<size_t>(h) * h);
    const float* src = weights + w_off;
    for (int o = 0; o < h; ++o) {
      for (int i = 0; i < h; ++i) {
        const size_t idx = (static_cast<size_t>(o) * h + i) * 3;
        m0[static_cast<size_t>(o) * h + i] = src[idx];
        m1[static_cast<size_t>(o) * h + i] = src[idx + 1];
        m2[static_cast<size_t>(o) * h + i] = src[idx + 2];
      }
    }
    layer.w0 = packWeights4(m0.data(), h, h);
    layer.w1 = packWeights4(m1.data(), h, h);
    layer.w2 = packWeights4(m2.data(), h, h);
    layer.bias.assign(biases + b_off, biases + b_off + h);
    w_off += static_cast<size_t>(h) * h * 3;
    b_off += static_cast<size_t>(h);
  }
  g_frame_tcn_models.push_back(std::move(model));
  return static_cast<int>(g_frame_tcn_models.size());
}

int UtauTTSDspFrameTCNRun(int handle, int frames, int hidden,
                          const double* in_state, double* out_state) {
  if (handle <= 0 || static_cast<size_t>(handle) > g_frame_tcn_models.size() ||
      frames <= 0 || hidden <= 0 || !in_state || !out_state) {
    return 0;
  }
  FrameTCNModel& m = *g_frame_tcn_models[static_cast<size_t>(handle - 1)];
  const size_t total = static_cast<size_t>(frames) * static_cast<size_t>(hidden);
  if (m.buf_a.size() < total) {
    m.buf_a.resize(total);
    m.buf_b.resize(total);
  }
  float* cur = m.buf_a.data();
  float* nxt = m.buf_b.data();
  for (size_t i = 0; i < total; ++i) {
    cur[i] = static_cast<float>(in_state[i]);
  }
  for (const FrameTCNLayer& layer : m.layers) {
    const int h = layer.hidden;
    const int d = layer.dilation;
    for (int t = 0; t < frames; ++t) {
      const float* cr = cur + static_cast<size_t>(t) * h;
      float* nr = nxt + static_cast<size_t>(t) * h;
      for (int o = 0; o < h; ++o) {
        nr[o] = cr[o] + layer.bias[static_cast<size_t>(o)];
      }
    }
    if (d < frames) {
      matmulAccumPacked(cur, h, layer.w0.data(), nullptr,
                        nxt + static_cast<size_t>(d) * h, h, frames - d);
    }
    matmulAccumPacked(cur, h, layer.w1.data(), nullptr, nxt, h, frames);
    if (d < frames) {
      matmulAccumPacked(cur + static_cast<size_t>(d) * h, h, layer.w2.data(), nullptr,
                        nxt, h, frames - d);
    }
    for (size_t i = 0; i < total; ++i) {
      nxt[i] = std::tanh(nxt[i]);
    }
    std::swap(cur, nxt);
  }
  for (size_t i = 0; i < total; ++i) {
    out_state[i] = static_cast<double>(cur[i]);
  }
  return 1;
}

}  // extern "C"
