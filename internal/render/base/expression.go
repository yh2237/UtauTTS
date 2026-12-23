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
		phone, u := &common.Phones[i], &p.Units[i]
		if phone.Silent {
			continue
		}
		hz := pitch.at(phone.NoteStartMS)
		phrase.Processing[i] = ClassicPhone{OtoPath: u.OtoPath, HasOnset: HasCVOnset(p, i), TargetF0Hz: hz}
		volume := 100.0
		if u.EnergyFactor > 0 {
			volume = math.Round(min(200, max(1, u.EnergyFactor*100)))
		}
		phone.Volume = math.Round(phoneVolume(u, volume, p.CVVCTransitionGain))
		u.ResamplerVolume = int(phone.Volume)
		u.SourceF0Hz = 0
		u.TargetF0Hz = hz
	}
	phrase.prepareTracks(cfg, pitch)
	return phrase
}

func prepareWorld(p *plan.Plan, cfg Config) (*WorldPhrase, error) {
	processing := make(worldTiming, len(p.Units))
	common := preparePhrase(p, cfg, processing)
	cache := NewSourceCache()
	pitches, rate, err := MeasureWorldPitches(p, &cache)
	if err != nil {
		return nil, err
	}
	reference := MedianFloat(NonzeroFloats(pitches))
	if reference <= 0 {
		reference = 220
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
		phone, u := &common.Phones[i], &p.Units[i]
		if phone.Silent {
			continue
		}
		phone.Volume = phoneVolume(u, 100, p.CVVCTransitionGain)
		u.SourceF0Hz = sourcePitches[i]
		hz := pitches[i]
		if hz <= 0 {
			hz = pitch.reference
		}
		u.TargetF0Hz = hz * pitch.factors[i] * pitch.edits.FactorAt(phone.NoteStartMS+phone.DurationMS/2) * PitchCurveFactorAt(cfg.PitchCurve, phone.NoteStartMS)
	}
	phrase.Levels = phoneLevels(p, common)
	phrase.Envelope = cfg.EnvelopeTarget.forPlan(p)
	phrase.prepareTracks(p, cfg, pitch)
	planner := worldPlanner{plan: p, timing: phrase, cfg: cfg}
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
			p.Units[i].IntonationFactor = factors[i]
		}
	}
	return phrasePitch{phones: r.Phones, pitches: pitches, factors: factors, edits: NewUnitPitch(p, cfg.ApplyPitch), curve: cfg.PitchCurve}
}

func phoneVolume(u *plan.Unit, volume, gain float64) float64 {
	if u.ResamplerVolumeOverride {
		volume = float64(u.ResamplerVolume)
	}
	if u.Role == "transition" {
		volume *= gain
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

func (r *ClassicPhrase) prepareTracks(cfg Config, pitch phrasePitch) {
	if cfg.PitchBase == nil && cfg.TargetF0 == nil {
		return
	}
	base, target := r.pitchTracks(pitch, 10.0, func(hz, ms float64) float64 {
		edits, curve := pitch.editFactors(ms)
		return hz * edits * curve
	})
	if cfg.PitchBase != nil {
		*cfg.PitchBase = base
	}
	if cfg.TargetF0 != nil {
		*cfg.TargetF0 = target
	}
}

func (r *WorldPhrase) prepareTracks(p *plan.Plan, cfg Config, pitch phrasePitch) {
	base, target := r.pitchTracks(pitch, worldrender.FramePeriodMS, func(hz, ms float64) float64 {
		edits, curve := pitch.editFactors(ms)
		return hz * (edits * curve)
	})
	if cfg.PitchBase != nil {
		*cfg.PitchBase = base
	}
	if cfg.ApplyPitch && cfg.World.Microprosody {
		applyMicroprosody(p, target.Hz, target.StartMS, target.FrameMS)
	}
	r.F0 = target
	if cfg.TargetF0 != nil {
		*cfg.TargetF0 = target
	}
}
