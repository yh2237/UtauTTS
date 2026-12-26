package base

import (
	"strings"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/worldrender"
)

func phoneLevels(p *plan.Plan, phrase *RenderPhrase) []worldrender.PhoneLevel {
	start := func(i int) float64 {
		placement := phrase.Phones[i].Placement
		return p.Units[i].NoteStartMS - placement.Preutter + placement.Overlap/2
	}
	var levels []worldrender.PhoneLevel
	unit := 0
	for _, phone := range p.PhoneTimings {
		if phone.LevelDB == 0 {
			continue
		}
		from, end := phone.StartMS, phone.StartMS+phone.DurationMS
		vowel := phone.Role == "nucleus"
		stop, sonorant := phoneManner(p.Language, phone.Symbol)
		for unit+1 < len(p.Units) && start(unit+1) <= from+5 {
			unit++
		}
		for i := unit; i < len(p.Units) && start(i) < end-5; i++ {
			to := end
			if i+1 < len(p.Units) && start(i+1) < end-5 {
				if stop {
					continue
				}
				to = start(i + 1)
			}
			if !p.Units[i].Silent {
				levels = append(levels, worldrender.PhoneLevel{
					StartMS: from + phrase.LeadingMS, EndMS: to + phrase.LeadingMS, LevelDB: phone.LevelDB,
					Volume: worldrender.Unit{Volume: phrase.Phones[i].Volume, VolumeSet: true, EnergyFactor: p.Units[i].EnergyFactor}.AmplitudeGain(),
					Vowel:  vowel, Stop: stop, Sonorant: vowel || sonorant,
				})
			}
			from = to
		}
	}
	return levels
}

func phoneManner(language, symbol string) (stop, sonorant bool) {
	if language != linguistics.LanguageEnglish && plan.ClosedPhone(language, symbol) {
		return true, false
	}
	switch strings.ToLower(symbol) {
	case "p", "t", "k", "b", "d", "g", "ch", "jh", "dx":
		return true, false
	case "m", "n", "ng", "l", "r", "w", "y", "ŋ", "ɲ", "ɾ", "j", "ʎ", "ʝ", "β", "ð", "ɣ", "j\u0303", "w\u0303":
		return false, true
	}
	return false, false
}
