package plan

import (
	"fmt"
	"math"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/oto"
	"github.com/yh2237/UtauTTS/internal/prosody"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

const (
	phoneJoinWidthMS = 30.0
	stopClosureRatio = 0.6
	releaseRiseDB    = 1.5
	phraseReleaseMS  = 60.0
	vowelReleaseMS   = 100.0
	consonantTailMS  = 10.0
)

type Join struct {
	AtMS    float64 `json:"at_ms"`
	WidthMS float64 `json:"width_ms"`
}

func (cfg Config) buildTimeline(p *Plan) error {
	if math.IsNaN(cfg.MoraDurationMS) || math.IsInf(cfg.MoraDurationMS, 0) {
		return fmt.Errorf("mora duration must be finite, got %v", cfg.MoraDurationMS)
	}
	if math.IsNaN(cfg.PauseDurationMS) || math.IsInf(cfg.PauseDurationMS, 0) {
		return fmt.Errorf("pause duration must be finite, got %v", cfg.PauseDurationMS)
	}
	if cfg.MoraDurationMS <= 0 {
		cfg.MoraDurationMS = DefaultMoraDurationMS
	}
	if cfg.PauseDurationMS <= 0 && !cfg.PauseDurationSet {
		cfg.PauseDurationMS = DefaultPauseDurationMS
	}
	for index, duration := range cfg.MoraDurationsMS {
		if math.IsNaN(duration) || math.IsInf(duration, 0) {
			return fmt.Errorf("mora duration at position %d must be finite, got %v", index, duration)
		}
	}
	p.MoraTimings, p.DurationMS = cfg.moraTimings(p.Morae)
	if p.Placement == PlaceBySinglePhone || cfg.PhoneLengthsMS == nil {
		if p.PhoneAligned() {
			return fmt.Errorf("phone placement requires phone lengths")
		}
		for i, m := range p.Morae {
			if m.Pause {
				continue
			}
			t := p.MoraTimings[i]
			spans := linguistics.PhoneSpans(m.Phones, t.DurationMS)
			for j, phone := range m.Phones {
				p.PhoneTimings = append(p.PhoneTimings, PhoneTiming{Position: i, Symbol: phone.Symbol, Role: phone.Role, StartMS: t.StartMS, DurationMS: spans[j]})
				t.StartMS += spans[j]
			}
		}
		return nil
	}
	if len(cfg.PhoneLengthsMS) != len(p.Morae) {
		return fmt.Errorf("phone lengths: got %d rows for %d units", len(cfg.PhoneLengthsMS), len(p.Morae))
	}
	for i, m := range p.Morae {
		if m.Pause {
			continue
		}
		row := cfg.PhoneLengthsMS[i]
		if len(m.Phones) == 0 || len(row) != len(m.Phones) {
			return fmt.Errorf("phone lengths at position %d: got %d values for %d phones", i, len(row), len(m.Phones))
		}
		for j, ms := range row {
			if !finite(ms) || ms < 0 {
				return fmt.Errorf("invalid phone length at position %d/%d: %v", i, j, ms)
			}
		}
	}
	p.PhoneTimings = VowelAlignedPhones(p.Morae, cfg.PhoneLengthsMS, p.MoraTimings)
	if !p.PhoneAligned() {
		p.PhoneTimingSource = "vowel-aligned"
	}
	return nil
}

func VowelAlignedPhones(morae []linguistics.Mora, lengths [][]float64, timings []prosody.MoraTiming) []PhoneTiming {
	var phones []PhoneTiming
	starts, vowels := make([]int, len(morae)+1), make([]int, len(morae)+1)
	for i, mora := range morae {
		starts[i], vowels[i] = len(phones), len(phones)
		if mora.Pause {
			continue
		}
		vowels[i] += onsetPhones(mora)
		for k, phone := range mora.Phones {
			phones = append(phones, PhoneTiming{Position: i, Symbol: phone.Symbol, Role: phone.Role, DurationMS: lengths[i][k]})
		}
	}
	starts[len(morae)], vowels[len(morae)] = len(phones), len(phones)

	sum := func(from, to int) float64 {
		total := 0.0
		for _, phone := range phones[from:to] {
			total += phone.DurationMS
		}
		return total
	}
	place := func(from, to int, startMS, scale float64) {
		for i := from; i < to; i++ {
			phones[i].StartMS = startMS
			phones[i].DurationMS *= scale
			startMS += phones[i].DurationMS
		}
	}
	for i, mora := range morae {
		if mora.Pause {
			continue
		}
		start, duration := timings[i].StartMS, timings[i].DurationMS
		if i == 0 || morae[i-1].Pause {
			onset, scale := sum(starts[i], vowels[i]), 1.0
			if i > 0 && onset > timings[i-1].DurationMS/2 {
				scale = timings[i-1].DurationMS / 2 / onset
			}
			place(starts[i], vowels[i], start-onset*scale, scale)
		}
		end := starts[i+1]
		if i+1 < len(morae) && !morae[i+1].Pause {
			end = vowels[i+1]
		}
		if vowels[i] == end {
			continue
		}
		scale := 1.0
		if total := sum(vowels[i], end); duration > total {
			phones[vowels[i]].DurationMS += duration - total
		} else if total > 0 {
			scale = duration / total
		}
		place(vowels[i], end, start, scale)
	}
	return phones
}

func onsetPhones(mora linguistics.Mora) int {
	count := 0
	for count < len(mora.Phones) && mora.Phones[count].Role == "onset" {
		count++
	}
	return count
}

type phoneUnit struct {
	entry                          oto.Entry
	unit                           Unit
	first, boundary, last          int
	release                        bool
	burst                          bool
	unreleased                     bool
	part                           float64
	closureMS, releaseMS, lengthMS float64
	fit                            *consonantFit
}

func (cfg Config) placeOnPhones(bank *voicebank.Bank, result *Plan, selections map[int]voicebank.Selection) error {
	morae := result.Morae
	phones := result.PhoneTimings
	for start := 0; start < len(morae); {
		if morae[start].Pause {
			start++
			continue
		}
		end, count := start, 0
		for ; end < len(morae) && !morae[end].Pause; end++ {
			count += len(morae[end].Phones)
		}
		releaseMS := phraseReleaseMS
		if end < len(morae) {
			releaseMS = min(releaseMS, result.MoraTimings[end].DurationMS/2)
		}
		units, err := cfg.phraseUnits(bank, morae, selections, start, end)
		if err != nil {
			return err
		}
		for i := range units {
			units[i].fit = cfg.fitConsonant(bank, &units[i], morae[start].Language, phones)
			if item := &units[i]; item.unit.Role != "mora" && !item.unit.Silent && item.boundary <= item.last && HasBurst(morae[start].Language, phones[item.boundary].Symbol) {
				if cfg.ExtendToClosure {
					if entry := bank.ExtendToClosure(item.entry); entry.Blank != item.entry.Blank {
						item.entry = entry
						item.unit.preserveTiming()
						item.unit.CutoffMS = entry.Blank
					}
				}
				profile := bank.CalibrateSpeech(item.entry)
				item.unreleased = IsUnreleased(morae[start].Language, phones[item.boundary].Symbol)
				item.burst = !item.unreleased && profile.PreutteranceRiseDB > releaseRiseDB
				item.closureMS, item.releaseMS, item.lengthMS = profile.ClosureStartMS, profile.ClosureEndMS, profile.TrimmedLengthMS
			}
		}
		placePhraseUnits(units, phones[:count], releaseMS)
		for _, item := range units {
			result.Units = append(result.Units, item.unit)
		}
		start, phones = end, phones[count:]
	}
	if count := len(result.Units); count > 0 {
		last := result.Units[count-1]
		result.DurationMS = max(result.DurationMS, last.NoteStartMS+last.DurationMS)
	}
	return nil
}

func (cfg Config) phraseUnits(bank *voicebank.Bank, morae []linguistics.Mora, selections map[int]voicebank.Selection, start, end int) ([]phoneUnit, error) {
	var units []phoneUnit
	vowel, count := 0, 0
	add := func(selection *voicebank.Selection, position int, role string) *Unit {
		span := selection.Span
		units = append(units, phoneUnit{
			entry: selection.Entry,
			unit:  cfg.unitFromSelection(selection, position, 0, 0, cfg.predictionAt(position), role),
			first: max(0, vowel+span.First), boundary: max(0, vowel+span.Boundary), last: vowel + span.Last,
			release: span.Release, part: span.Part,
		})
		return &units[len(units)-1].unit
	}
	for position := start; position < end; position++ {
		mora := morae[position]
		selection, ok := selections[position]
		if !ok {
			count += len(mora.Phones)
			continue
		}
		vowel = count + onsetPhones(mora)
		for index := range selection.Onsets {
			add(&selection.Onsets[index], position, "ending")
		}
		if selection.Transition != nil {
			add(selection.Transition, position, "transition")
		}
		main := add(&selection, position, "mora")
		main.TransitionJoinScore = selection.TransitionJoinScore
		cfg.attachProfile(bank, &selection, main, mora, false)
		for index := range selection.Endings {
			ending := &selection.Endings[index]
			unit := add(ending, position, "ending")
			unit.CodaPhones = append([]string(nil), ending.CodaPhones...)
			cfg.attachProfile(bank, ending, unit, mora, false)
		}
		count += len(mora.Phones)
	}
	for i := range units {
		units[i].last = min(units[i].last, count-1)
	}
	return withoutCovered(units), nil
}

func withoutCovered(units []phoneUnit) []phoneUnit {
	result := make([]phoneUnit, 0, len(units))
	for i, item := range units {
		covered := false
		for j, other := range units {
			covers := j != i && item.part == 0 && other.first <= item.first && other.last >= item.last
			same := other.first == item.first && other.last == item.last
			if covers && (!same || other.unit.Role == "mora" || j < i) {
				covered = true
				break
			}
		}
		if item.unit.Role == "mora" || !covered {
			result = append(result, item)
		}
	}
	return result
}

func placePhraseUnits(units []phoneUnit, phones []PhoneTiming, releaseMS float64) {
	endMS := func(phone int) float64 { return phones[phone].StartMS + phones[phone].DurationMS }
	for i := range units {
		item := &units[i]
		if item.closureMS > 0 && (item.unreleased || i+1 < len(units) && units[i+1].first <= item.boundary) {
			item.burst = false
			item.unit.preserveTiming()
			item.unit.PreutteranceMS = item.closureMS
		}
		if item.part > 0 {
			phone := phones[item.boundary]
			item.unit.NoteStartMS = phone.StartMS + phone.DurationMS*item.part
			width := min(phoneJoinWidthMS*2, phone.DurationMS*item.part)
			item.unit.Join = &Join{AtMS: item.unit.NoteStartMS - width/2, WidthMS: width}
			continue
		}
		if item.boundary > item.last && !item.release {
			item.unit.NoteStartMS = endMS(item.last)
		} else if item.boundary > item.last {
			item.unit.NoteStartMS = endMS(item.last) - min(vowelReleaseMS, phones[item.last].DurationMS/2)
		} else {
			item.unit.NoteStartMS = phones[item.boundary].StartMS
			if item.burst {
				item.unit.NoteStartMS += phones[item.boundary].DurationMS * stopClosureRatio
			}
		}
		if item.fit != nil {
			beforeSilence := i+1 == len(units) || units[i+1].fit != nil && units[i+1].fit.gap
			item.fit.place(&item.unit, phones[item.first].StartMS, beforeSilence)
		}
		if i == 0 || item.first > units[i-1].last+1 || item.fit != nil && item.fit.gap {
			continue
		}
		join := &Join{AtMS: phones[item.first].StartMS, WidthMS: phoneJoinWidthMS}
		if item.first <= units[i-1].last {
			join.AtMS += phones[item.first].DurationMS / 2
			join.WidthMS = min(join.WidthMS, phones[item.first].DurationMS)
		}
		item.unit.Join = join
		if previous := &units[i-1].unit; previous.NoteStartMS > join.AtMS-join.WidthMS/2 {
			shift := previous.NoteStartMS - (join.AtMS - join.WidthMS/2)
			previous.preserveTiming()
			previous.PreutteranceMS = max(0, previous.PreutteranceMS-shift)
			previous.NoteStartMS -= shift
		}
	}
	for i := range units {
		unit := &units[i].unit
		if i+1 < len(units) && units[i+1].unit.Join != nil {
			unit.DurationMS = max(0, units[i+1].unit.NoteStartMS-unit.NoteStartMS)
			continue
		}
		unit.DurationMS = endMS(units[i].last) - unit.NoteStartMS
		if units[i].boundary > units[i].last && !units[i].release && units[i].fit == nil {
			unit.DurationMS = consonantTailMS
		}
		if i+1 == len(units) && units[i].release {
			unit.DurationMS += releaseMS
		}
	}
	for i := range units {
		if units[i].burst && units[i].closureMS > 0 {
			units[i].fitClosure(phones[units[i].boundary].StartMS)
		}
		if units[i].unreleased && units[i].closureMS > 0 {
			units[i].holdClosure(phones[units[i].boundary].StartMS)
		}
		if units[i].fit != nil {
			units[i].fit.apply(&units[i].unit)
		}
	}
}

func (item *phoneUnit) fitClosure(startMS float64) {
	closure, release := startMS-item.unit.NoteStartMS, item.releaseMS-item.unit.PreutteranceMS
	if item.releaseMS <= item.closureMS || release <= closure {
		return
	}
	rest := max(1, item.lengthMS-item.releaseMS)
	item.unit.SpeechSourceAnchorsMS = []float64{0, item.closureMS, item.releaseMS, item.releaseMS + rest}
	item.unit.SpeechTargetAnchorsMS = []float64{closure - item.closureMS, closure, release, release + rest}
}

func (item *phoneUnit) holdClosure(startMS float64) {
	end := item.lengthMS
	if item.releaseMS > 0 {
		end = item.releaseMS - burstLeadMS
	}
	closure, rest := startMS-item.unit.NoteStartMS, max(1, end-item.closureMS)
	item.unit.SpeechSourceAnchorsMS = []float64{0, item.closureMS, item.closureMS + rest}
	item.unit.SpeechTargetAnchorsMS = []float64{closure - item.closureMS, closure, closure + max(rest, item.unit.DurationMS-closure+fittedTailMS)}
}
