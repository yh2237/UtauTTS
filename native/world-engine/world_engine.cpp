#include "world_engine.h"

#include <algorithm>
#include <cstdio>
#include <exception>
#include <vector>

#include "world/cheaptrick.h"
#include "world/common.h"
#include "world/d4c.h"
#include "world/harvest.h"
#include "world/synthesis.h"
#include "world/synthesisrealtime.h"

namespace {
constexpr double kF0Floor = 71.0;
constexpr double kF0Ceil = 1100.0;

int fail(const char* message, char* error, int capacity) {
  if (error != nullptr && capacity > 0) {
    std::snprintf(error, static_cast<size_t>(capacity), "%s", message);
  }
  return 0;
}

int synthesis_length(int frames, int sample_rate, double frame_period_ms) {
  if (frames < 2 || sample_rate <= 0 || frame_period_ms <= 0.0) return 0;
  return static_cast<int>((frames - 1) * frame_period_ms / 1000.0 *
                          sample_rate) + 1;
}
}

int UtauTTSWorldAnalysisShape(UtauTTSWorldAnalysisShapeRequest* request,
                              char* error, int error_capacity) {
  if (request == nullptr || request->sample_count < 2 ||
      request->sample_rate <= 0 || request->frame_period_ms <= 0.0) {
    return fail("invalid WORLD analysis shape", error, error_capacity);
  }
  HarvestOption harvest{};
  InitializeHarvestOption(&harvest);
  harvest.frame_period = request->frame_period_ms;
  harvest.f0_floor = kF0Floor;
  harvest.f0_ceil = kF0Ceil;
  CheapTrickOption cheaptrick{};
  InitializeCheapTrickOption(request->sample_rate, &cheaptrick);
  cheaptrick.f0_floor = kF0Floor;
  request->frame_count = GetSamplesForHarvest(
      request->sample_rate, request->sample_count, harvest.frame_period);
  request->fft_size =
      GetFFTSizeForCheapTrick(request->sample_rate, &cheaptrick);
  if (request->frame_count < 2 || request->fft_size <= 0) {
    return fail("WORLD returned an empty analysis shape", error,
                error_capacity);
  }
  return 1;
}

int UtauTTSWorldF0(const double* samples, int count, int rate, double frame_ms,
                    double* output, int capacity, char* error, int error_capacity) {
  UtauTTSWorldAnalysisShapeRequest shape{count, rate, frame_ms, 0, 0};
  if (!UtauTTSWorldAnalysisShape(&shape, error, error_capacity)) return 0;
  if (!samples || !output || capacity < shape.frame_count)
    return fail("invalid F0 buffers", error, error_capacity);
  try {
    HarvestOption option{};
    InitializeHarvestOption(&option);
    option.frame_period = frame_ms;
    option.f0_floor = kF0Floor;
    option.f0_ceil = kF0Ceil;
    std::vector<double> times(shape.frame_count);
    Harvest(samples, count, rate, &option, times.data(), output);
    return shape.frame_count;
  } catch (const std::exception& e) {
    return fail(e.what(), error, error_capacity);
  }
}

int UtauTTSWorldAnalyze(const UtauTTSWorldAnalysisRequest* request,
                        char* error, int error_capacity) {
  return UtauTTSWorldAnalyzeD4C(request, 0, error, error_capacity);
}

int UtauTTSWorldAnalyzeD4C(const UtauTTSWorldAnalysisRequest* request,
                           double d4c_threshold, char* error,
                           int error_capacity) {
  if (request == nullptr || request->samples == nullptr ||
      request->f0 == nullptr || request->spectrum == nullptr ||
      request->aperiodicity == nullptr) {
    return fail("invalid WORLD analysis buffers", error, error_capacity);
  }
  UtauTTSWorldAnalysisShapeRequest shape{
      request->sample_count, request->sample_rate, request->frame_period_ms, 0,
      0};
  if (!UtauTTSWorldAnalysisShape(&shape, error, error_capacity)) return 0;
  try {
    HarvestOption harvest{};
    InitializeHarvestOption(&harvest);
    harvest.frame_period = request->frame_period_ms;
    harvest.f0_floor = kF0Floor;
    harvest.f0_ceil = kF0Ceil;
    const int frame_count = request->input_f0 != nullptr &&
                                    request->input_f0_count >= 2
                                ? request->input_f0_count
                                : shape.frame_count;
    std::vector<double> time_axis(static_cast<size_t>(frame_count));
    for (int frame = 0; frame < frame_count; ++frame) {
      time_axis[frame] = frame * request->frame_period_ms / 1000.0;
    }
    if (request->input_f0 != nullptr && request->input_f0_count == frame_count) {
      std::copy(request->input_f0, request->input_f0 + frame_count,
                request->f0);
    } else {
      Harvest(request->samples, request->sample_count, request->sample_rate,
              &harvest, time_axis.data(), request->f0);
    }

    const int bins = shape.fft_size / 2 + 1;
    std::vector<double*> spectrum_rows(static_cast<size_t>(frame_count));
    std::vector<double*> aperiodicity_rows(
        static_cast<size_t>(frame_count));
    for (int frame = 0; frame < frame_count; ++frame) {
      spectrum_rows[frame] =
          request->spectrum + static_cast<size_t>(frame) * bins;
      aperiodicity_rows[frame] =
          request->aperiodicity + static_cast<size_t>(frame) * bins;
    }

    CheapTrickOption cheaptrick{};
    InitializeCheapTrickOption(request->sample_rate, &cheaptrick);
    cheaptrick.f0_floor = kF0Floor;
    cheaptrick.fft_size = shape.fft_size;
    CheapTrick(request->samples, request->sample_count, request->sample_rate,
               time_axis.data(), request->f0, frame_count, &cheaptrick,
               spectrum_rows.data());
    D4COption d4c{};
    InitializeD4COption(&d4c);
    d4c.threshold = d4c_threshold;
    D4C(request->samples, request->sample_count, request->sample_rate,
        time_axis.data(), request->f0, frame_count, shape.fft_size, &d4c,
        aperiodicity_rows.data());
    return 1;
  } catch (const std::exception& exception) {
    return fail(exception.what(), error, error_capacity);
  } catch (...) {
    return fail("unknown WORLD analysis error", error, error_capacity);
  }
}

int UtauTTSWorldSynthesize(const UtauTTSWorldSynthesisRequest* request,
                           char* error, int error_capacity) {
  if (request == nullptr) {
    return fail("invalid WORLD synthesis request", error, error_capacity);
  }
  const int required = synthesis_length(request->frame_count,
                                        request->sample_rate,
                                        request->frame_period_ms);
  if (request->f0 == nullptr || request->spectrum == nullptr ||
      request->aperiodicity == nullptr || request->output == nullptr ||
      request->fft_size <= 0 || request->output_count < required ||
      required <= 0) {
    return fail("invalid WORLD synthesis buffers", error, error_capacity);
  }
  try {
    const int bins = request->fft_size / 2 + 1;
    std::vector<double*> spectrum_rows(
        static_cast<size_t>(request->frame_count));
    std::vector<double*> aperiodicity_rows(
        static_cast<size_t>(request->frame_count));
    for (int frame = 0; frame < request->frame_count; ++frame) {
      spectrum_rows[frame] = const_cast<double*>(
          request->spectrum + static_cast<size_t>(frame) * bins);
      aperiodicity_rows[frame] = const_cast<double*>(
          request->aperiodicity + static_cast<size_t>(frame) * bins);
    }
    std::fill(request->output, request->output + request->output_count, 0.0);
    SynthesisParallel(request->f0, request->frame_count,
                      spectrum_rows.data(), aperiodicity_rows.data(),
                      request->fft_size, request->frame_period_ms,
                      request->sample_rate, required, request->output, 0);
    return 1;
  } catch (const std::exception& exception) {
    return fail(exception.what(), error, error_capacity);
  } catch (...) {
    return fail("unknown WORLD synthesis error", error, error_capacity);
  }
}

namespace {

// WorldSynthesizerは足したスペクトルを指すだけなので、取り出し終わるまでここで持つ。
struct WorldStream {
  WorldSynthesizer synth;
  int bins;
  int ring;
  std::vector<std::vector<double>> spectrum;
  std::vector<std::vector<double>> aperiodicity;
  std::vector<std::vector<double*>> spectrum_rows;
  std::vector<std::vector<double*>> aperiodicity_rows;
  std::vector<double> f0;
};

}  // namespace

void* UtauTTSWorldStreamOpen(int sample_rate, double frame_period_ms,
                             int fft_size, int buffer_size, int ring_size) {
  if (sample_rate <= 0 || frame_period_ms <= 0 || fft_size <= 0 ||
      buffer_size <= 0 || ring_size <= 0) {
    return nullptr;
  }
  try {
    auto* stream = new WorldStream();
    InitializeSynthesizer(sample_rate, frame_period_ms, fft_size, buffer_size,
                          ring_size, &stream->synth);
    stream->bins = fft_size / 2 + 1;
    stream->ring = ring_size;
    stream->spectrum.resize(ring_size);
    stream->aperiodicity.resize(ring_size);
    stream->spectrum_rows.resize(ring_size);
    stream->aperiodicity_rows.resize(ring_size);
    return stream;
  } catch (...) {
    return nullptr;
  }
}

int UtauTTSWorldStreamAdd(void* handle, const double* f0, int frame_count,
                          const double* spectrum, const double* aperiodicity) {
  auto* stream = static_cast<WorldStream*>(handle);
  if (stream == nullptr || f0 == nullptr || spectrum == nullptr ||
      aperiodicity == nullptr || frame_count <= 0) {
    return 0;
  }
  WorldSynthesizer& synth = stream->synth;
  if (synth.head_pointer - synth.current_pointer2 == stream->ring) return 0;
  const int slot = synth.head_pointer % stream->ring;
  const size_t values = static_cast<size_t>(frame_count) * stream->bins;
  stream->spectrum[slot].assign(spectrum, spectrum + values);
  stream->aperiodicity[slot].assign(aperiodicity, aperiodicity + values);
  stream->spectrum_rows[slot].resize(frame_count);
  stream->aperiodicity_rows[slot].resize(frame_count);
  for (int frame = 0; frame < frame_count; ++frame) {
    stream->spectrum_rows[slot][frame] =
        stream->spectrum[slot].data() + static_cast<size_t>(frame) * stream->bins;
    stream->aperiodicity_rows[slot][frame] =
        stream->aperiodicity[slot].data() +
        static_cast<size_t>(frame) * stream->bins;
  }
  stream->f0.assign(f0, f0 + frame_count);
  return AddParameters(stream->f0.data(), frame_count,
                       stream->spectrum_rows[slot].data(),
                       stream->aperiodicity_rows[slot].data(), &synth);
}

int UtauTTSWorldStreamSynthesize(void* handle, double* output) {
  auto* stream = static_cast<WorldStream*>(handle);
  if (stream == nullptr || output == nullptr) return 0;
  if (Synthesis2(&stream->synth) == 0) return 0;
  std::copy(stream->synth.buffer,
            stream->synth.buffer + stream->synth.buffer_size, output);
  return 1;
}

void UtauTTSWorldStreamClose(void* handle) {
  auto* stream = static_cast<WorldStream*>(handle);
  if (stream == nullptr) return;
  DestroySynthesizer(&stream->synth);
  delete stream;
}

int UtauTTSWorldAnalyzeFlat(const double* samples, int sample_count,
                            int sample_rate, double frame_period_ms,
                            const double* input_f0, int input_f0_count,
                            double* f0, double* spectrum, double* aperiodicity,
                            char* error, int error_capacity) {
  UtauTTSWorldAnalysisRequest request{samples,
                                      sample_count,
                                      sample_rate,
                                      frame_period_ms,
                                      input_f0,
                                      input_f0_count,
                                      f0,
                                      spectrum,
                                      aperiodicity};
  return UtauTTSWorldAnalyze(&request, error, error_capacity);
}

int UtauTTSWorldAnalyzeD4CFlat(const double* samples, int sample_count,
                               int sample_rate, double frame_period_ms,
                               const double* input_f0, int input_f0_count,
                               double d4c_threshold, double* f0,
                               double* spectrum, double* aperiodicity,
                               char* error, int error_capacity) {
  UtauTTSWorldAnalysisRequest request{samples,
                                      sample_count,
                                      sample_rate,
                                      frame_period_ms,
                                      input_f0,
                                      input_f0_count,
                                      f0,
                                      spectrum,
                                      aperiodicity};
  return UtauTTSWorldAnalyzeD4C(&request, d4c_threshold, error, error_capacity);
}

int UtauTTSWorldSynthesizeFlat(const double* f0, int frame_count,
                               const double* spectrum,
                               const double* aperiodicity, int fft_size,
                               double frame_period_ms, int sample_rate,
                               double* output, int output_count, char* error,
                               int error_capacity) {
  UtauTTSWorldSynthesisRequest request{f0,      frame_count, spectrum,
                                       aperiodicity, fft_size, frame_period_ms,
                                       sample_rate, output, output_count};
  return UtauTTSWorldSynthesize(&request, error, error_capacity);
}

void UtauTTSWorldSetThreads(int threads) {
  WorldSetMaxThreads(threads);
}
