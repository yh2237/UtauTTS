package base

import (
	"math"

	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/voicebank"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

type ClassicPhrase struct {
	*RenderPhrase
	Voicebank  string
	Tone       int
	TargetAt   func(float64) float64
	Processing []ClassicPhone
}

type ClassicPhone struct {
	OtoPath    string
	HasOnset   bool
	TargetF0Hz float64
}

func HasCVOnset(p *plan.Plan, i int) bool {
	u := p.Units[i]
	if u.Silent || u.Role != "mora" || IsVCVUnit(u) || SingleCVOnset(p, u) == "" {
		return false
	}
	if p.SingleCV {
		return true
	}
	if u.AliasKind != string(voicebank.AliasCV) {
		return false
	}
	return (i == 0 || p.Units[i-1].Position != u.Position) &&
		(i+1 == len(p.Units) || p.Units[i+1].Position != u.Position)
}

func prepareClassic(p *plan.Plan, cfg Config) *ClassicPhrase {
	common := preparePhrase(p, cfg, classicTiming{})
	reference, ok := voicebank.ToneFrequency(p.Tone)
	if !ok {
		reference, _ = voicebank.ToneFrequency(voicebank.DefaultTone)
	}
	pitches := make([]float64, len(common.Phones))
	for i := range pitches {
		pitches[i] = reference
	}
	pitch := common.preparePitch(p, cfg, pitches)
	pitch.reference = reference
	phrase := &ClassicPhrase{RenderPhrase: common, Voicebank: p.Voicebank,
		Tone:     max(0, min(127, int(math.Round(69+12*math.Log2(reference/440))))),
		TargetAt: pitch.at, Processing: make([]ClassicPhone, len(common.Phones))}
	for i := range common.Phones {
		phone, u, report := &common.Phones[i], &p.Units[i], &common.report.Units[i]
		if phone.Silent {
			continue
		}
		hz := pitch.at(phone.NoteStartMS)
		phrase.Processing[i] = ClassicPhone{OtoPath: u.OtoPath, HasOnset: HasCVOnset(p, i), TargetF0Hz: hz}
		phone.Volume = math.Round(EffectiveVolumePercent(*u, p.CVVCTransitionGain))
		report.EffectiveVolume, report.TargetF0Hz = int(phone.Volume), hz
	}
	phrase.prepareTracks(pitch)
	return phrase
}

type measurePitches func(*plan.Plan, *SourceCache) ([]float64, int, error)

const fallbackPitchHz = 220.0

func prepareWorld(p *plan.Plan, cfg Config, measure measurePitches) (*WorldPhrase, error) {
	processing := make(worldTiming, len(p.Units))
	common := preparePhrase(p, cfg, processing)
	cache := NewSourceCache()
	pitches, rate, err := measure(p, &cache)
	if err != nil {
		return nil, err
	}
	reference := MedianFloat(NonzeroFloats(pitches))
	if reference <= 0 {
		reference = fallbackPitchHz
	}
	sourcePitches := pitches
	if cfg.LevelSourcePitch {
		pitches = make([]float64, len(sourcePitches))
		for i := range pitches {
			pitches[i] = reference
		}
	}
	pitch := common.preparePitch(p, cfg, pitches)
	pitch.reference = reference
	ApplyTonePitch(p, pitch.factors, pitch.reference)
	phrase := &WorldPhrase{RenderPhrase: common, Processing: processing, SampleRate: rate, Cache: &cache}
	for i := range common.Phones {
		phone, report := &common.Phones[i], &common.report.Units[i]
		report.CVTimingApplied, report.CVTimingWarnings = phone.Timing.CVApplied, phone.Timing.CVWarnings
		report.StretchAdapted, report.StretchLimitReason = phone.Timing.StretchAdapted, phone.Timing.StretchLimitReason
		if phone.Silent {
			continue
		}
		report.CodaBoundaryLimited = phone.Placement.CodaLimited
		phone.Volume = basePhoneVolume(&p.Units[i], p.CVVCTransitionGain)
		report.SourceF0Hz = sourcePitches[i]
		hz := pitches[i]
		if hz <= 0 {
			hz = pitch.reference
		}
		report.TargetF0Hz = hz * pitch.factors[i] * pitch.edits.FactorAt(phone.NoteStartMS+phone.DurationMS/2) * PitchCurveFactorAt(cfg.PitchCurve, phone.NoteStartMS)
	}
	phrase.Levels = phoneLevels(p, common)
	if cfg.EnvelopeTarget != nil {
		phrase.Envelope = cfg.EnvelopeTarget(p, common.LeadingMS)
	}
	phrase.prepareTracks(cfg, pitch)
	planner := worldPlanner{plan: p, timing: phrase, cfg: cfg, format: FormatProfileFor(p)}
	planner.prepare()
	return phrase, nil
}

func (r *RenderPhrase) preparePitch(p *plan.Plan, cfg Config, pitches []float64) phrasePitch {
	factors := IdentityFactors(len(r.Phones))
	if cfg.ApplyPitch && !cfg.LevelSourcePitch {
		factors = AnalyzeIntonationFromPitches(p, r.Phones, pitches, cfg.IntonationStrength)
	}
	for i := range r.Phones {
		if !r.Phones[i].Silent {
			r.report.Units[i].IntonationFactor = factors[i]
		}
	}
	return phrasePitch{phones: r.Phones, pitches: pitches, factors: factors, edits: NewUnitPitch(p, cfg.ApplyPitch), curve: cfg.PitchCurve}
}

const maxEffectiveVolumeGain = 1.5

// EffectiveVolumeGainは、レンダラーに関係なく同じ規則で音量を合成する。
// resampler_volumeの上書きを土台に、energy_factorと遷移の音量倍率を掛ける。
func EffectiveVolumeGain(u plan.Unit, transitionGain float64) float64 {
	volume := 100.0
	if u.ResamplerVolumeOverride {
		volume = float64(u.ResamplerVolume)
	}
	energy := u.EnergyFactor
	if energy <= 0 || math.IsNaN(energy) || math.IsInf(energy, 0) {
		energy = 1
	}
	gain := volume / 100 * energy
	if u.Role == "transition" {
		gain *= transitionGain
	}
	if math.IsNaN(gain) || math.IsInf(gain, 0) {
		return 0
	}
	return math.Min(maxEffectiveVolumeGain, math.Max(0, gain))
}

// EffectiveVolumePercentは実効音量をUTAUの0..200スケールのパーセントで返す。
func EffectiveVolumePercent(u plan.Unit, transitionGain float64) float64 {
	return EffectiveVolumeGain(u, transitionGain) * 100
}

// basePhoneVolumeはWORLD側でEnergyFactorを別に掛けるための土台の音量。
func basePhoneVolume(u *plan.Unit, transitionGain float64) float64 {
	volume := 100.0
	if u.ResamplerVolumeOverride {
		volume = float64(u.ResamplerVolume)
	}
	if u.Role == "transition" {
		volume *= transitionGain
	}
	return volume
}

type phrasePitch struct {
	phones           []RenderPhone
	pitches, factors []float64
	reference        float64
	edits            *UnitPitch
	curve            *PitchCurve
}

func (pitch phrasePitch) editFactors(ms float64) (edits, curve float64) {
	return pitch.edits.FactorAt(ms), PitchCurveFactorAt(pitch.curve, ms)
}

func (pitch phrasePitch) at(ms float64) float64 {
	edits, curve := pitch.editFactors(ms)
	return F0AtTime(pitch.phones, pitch.pitches, pitch.factors, pitch.reference, ms) * edits * curve
}

func (r *RenderPhrase) pitchTracks(pitch phrasePitch, frameMS float64, targetHz func(baseHz, ms float64) float64) (F0Track, F0Track) {
	start := -r.LeadingMS
	count := max(2, int(math.Ceil(r.OutputDurationMS/frameMS))+2)
	base := PitchBaseTrack(pitch.phones, pitch.pitches, pitch.factors, pitch.reference, start, frameMS, count)
	target := F0Track{StartMS: start, FrameMS: frameMS, Hz: make([]float64, count)}
	for i, hz := range base.Hz {
		target.Hz[i] = targetHz(hz, start+float64(i)*frameMS)
	}
	return base, target
}

func (r *ClassicPhrase) prepareTracks(pitch phrasePitch) {
	base, target := r.pitchTracks(pitch, 10.0, func(hz, ms float64) float64 {
		edits, curve := pitch.editFactors(ms)
		return hz * edits * curve
	})
	r.report.PitchBase, r.report.TargetF0 = &base, &target
}

func (r *WorldPhrase) prepareTracks(cfg Config, pitch phrasePitch) {
	base, target := r.pitchTracks(pitch, worldrender.FramePeriodMS, func(hz, ms float64) float64 {
		edits, curve := pitch.editFactors(ms)
		return hz * (edits * curve)
	})
	if cfg.ApplyPitch {
		for _, detail := range cfg.PitchDetails {
			detail.applyTo(target)
		}
	}
	r.F0 = target
	r.report.PitchBase, r.report.TargetF0 = &base, &target
}
