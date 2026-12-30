#include "world_engine.h"

#include <algorithm>
#include <atomic>
#include <cstdio>
#include <exception>
#include <numeric>
#include <string>
#include <vector>

#ifdef __EMSCRIPTEN_PTHREADS__
#include <system_error>
#include <thread>
#endif

#include "world/cheaptrick.h"
#include "world/common.h"
#include "world/d4c.h"
#include "world/harvest.h"
#include "world/synthesis.h"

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

int unit_frames(const double* input_f0, int input_f0_count,
                const UtauTTSWorldAnalysisShapeRequest& shape) {
  return input_f0 != nullptr && input_f0_count >= 2 ? input_f0_count
                                                    : shape.frame_count;
}

int analyze_unit(const UtauTTSWorldUnit& unit, int sample_rate,
                 double frame_period_ms, double d4c_threshold, char* error,
                 int error_capacity) {
  UtauTTSWorldAnalysisShapeRequest shape{unit.sample_count, sample_rate,
                                         frame_period_ms, 0, 0};
  if (!UtauTTSWorldAnalysisShape(&shape, error, error_capacity)) return 0;
  const int frame_count =
      unit_frames(unit.input_f0, unit.input_f0_count, shape);
  if (unit.samples == nullptr || unit.f0 == nullptr ||
      unit.spectrum == nullptr || unit.aperiodicity == nullptr ||
      unit.first_frame < 0 || unit.spectrum_frames < 0 ||
      unit.spectrum_frames > frame_count - unit.first_frame) {
    return fail("invalid WORLD analysis buffers", error, error_capacity);
  }
  try {
    std::vector<double> time_axis(static_cast<size_t>(frame_count));
    for (int frame = 0; frame < frame_count; ++frame) {
      time_axis[frame] = frame * frame_period_ms / 1000.0;
    }
    if (unit.input_f0 != nullptr && unit.input_f0_count == frame_count) {
      std::copy(unit.input_f0, unit.input_f0 + frame_count, unit.f0);
    } else {
      HarvestOption harvest{};
      InitializeHarvestOption(&harvest);
      harvest.frame_period = frame_period_ms;
      harvest.f0_floor = kF0Floor;
      harvest.f0_ceil = kF0Ceil;
      Harvest(unit.samples, unit.sample_count, sample_rate, &harvest,
              time_axis.data(), unit.f0);
    }
    const int frames = unit.spectrum_frames;
    if (frames == 0) return 1;

    const size_t bins = static_cast<size_t>(shape.fft_size / 2 + 1);
    const double* times = time_axis.data() + unit.first_frame;
    const double* f0 = unit.f0 + unit.first_frame;
    std::vector<double*> rows(static_cast<size_t>(frames));
    const auto rows_of = [&](double* values) {
      for (size_t frame = 0; frame < rows.size(); ++frame)
        rows[frame] = values + frame * bins;
      return rows.data();
    };

    CheapTrickOption cheaptrick{};
    InitializeCheapTrickOption(sample_rate, &cheaptrick);
    cheaptrick.f0_floor = kF0Floor;
    cheaptrick.fft_size = shape.fft_size;
    CheapTrick(unit.samples, unit.sample_count, sample_rate, times, f0, frames,
               &cheaptrick, rows_of(unit.spectrum));

    D4COption d4c{};
    InitializeD4COption(&d4c);
    d4c.threshold = d4c_threshold;
    D4C(unit.samples, unit.sample_count, sample_rate, times, f0, frames,
        shape.fft_size, &d4c, rows_of(unit.aperiodicity));
    return 1;
  } catch (const std::exception& exception) {
    return fail(exception.what(), error, error_capacity);
  } catch (...) {
    return fail("unknown WORLD analysis error", error, error_capacity);
  }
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
  if (request == nullptr) {
    return fail("invalid WORLD analysis request", error, error_capacity);
  }
  UtauTTSWorldAnalysisShapeRequest shape{
      request->sample_count, request->sample_rate, request->frame_period_ms, 0,
      0};
  if (!UtauTTSWorldAnalysisShape(&shape, error, error_capacity)) return 0;
  const UtauTTSWorldUnit unit{
      request->samples, request->input_f0, request->f0, request->spectrum,
      request->aperiodicity, request->sample_count, request->input_f0_count, 0,
      unit_frames(request->input_f0, request->input_f0_count, shape)};
  return UtauTTSWorldAnalyzeUnits(&unit, 1, request->sample_rate,
                                  request->frame_period_ms, 0, error,
                                  error_capacity);
}

int UtauTTSWorldAnalyzeUnits(const UtauTTSWorldUnit* units, int count,
                             int sample_rate, double frame_period_ms,
                             double d4c_threshold, char* error,
                             int error_capacity) {
  if (units == nullptr || count <= 0) {
    return fail("invalid WORLD analysis units", error, error_capacity);
  }
  std::vector<int> order(static_cast<size_t>(count));
  std::iota(order.begin(), order.end(), 0);
  const auto cost = [&](int i) {
    return units[i].input_f0 == nullptr ? units[i].sample_count : 0;
  };
  std::stable_sort(order.begin(), order.end(),
                   [&](int a, int b) { return cost(a) > cost(b); });
  std::atomic<int> next(0);
  std::vector<std::string> errors(static_cast<size_t>(count));
  auto work = [&]() {
    for (int i = next++; i < count; i = next++) {
      const size_t index = static_cast<size_t>(order[i]);
      char message[256] = {};
      if (!analyze_unit(units[index], sample_rate, frame_period_ms,
                        d4c_threshold, message, sizeof(message))) {
        errors[index] = message;
      }
    }
  };
#ifdef __EMSCRIPTEN_PTHREADS__
  std::vector<std::thread> helpers;
  try {
    for (int worker = 1; worker < std::min(WorldMaxThreads(), count); ++worker)
      helpers.emplace_back(work);
  } catch (const std::system_error&) {
  }
#endif
  work();
#ifdef __EMSCRIPTEN_PTHREADS__
  for (std::thread& helper : helpers) helper.join();
#endif
  for (const std::string& message : errors) {
    if (!message.empty()) return fail(message.c_str(), error, error_capacity);
  }
  return 1;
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
