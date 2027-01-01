package phonemizer

import (
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/notation"
	"github.com/yh2237/UtauTTS/internal/phonetics"
	"github.com/yh2237/UtauTTS/internal/voicebank"
)

type approximatePhonemizer struct {
	id, language string
	sounds       func(morae []linguistics.Mora) []speechSound
}

var approximateSounds = map[string]func(morae []linguistics.Mora) []speechSound{
	linguistics.LanguageJapanese: japaneseSounds, linguistics.LanguageEnglish: englishSounds,
	linguistics.LanguageChinese: chineseSounds, linguistics.LanguageSpanish: spanishSounds, linguistics.LanguageKorean: koreanSounds,
}

func approximatePhonemizers() []Phonemizer {
	var result []Phonemizer
	for _, language := range linguistics.Languages {
		if language.Approximate == "" {
			continue
		}
		sounds := approximateSounds[language.Code]
		if sounds == nil {
			sounds = syllableSounds
		}
		result = append(result, approximatePhonemizer{id: language.Approximate, language: language.Code, sounds: sounds})
	}
	return result
}

func (p approximatePhonemizer) ID() string       { return p.id }
func (p approximatePhonemizer) Language() string { return p.language }

type speechSound struct {
	ipa        string
	phone, end int
	part       float64
	nucleus    bool
	coda       bool
	moraic     bool
	split      phoneSounds
	variant    string
	variance   float64
}

func (s speechSound) distance(target string) float64 {
	distance := phonetics.Distance(s.ipa, target)
	if s.variant != "" {
		distance = min(distance, phonetics.Distance(s.variant, target)+s.variance)
	}
	return distance
}

func (p approximatePhonemizer) Aliases(utterance linguistics.Utterance, config voicebank.AliasConfig) ([]voicebank.AliasHints, error) {
	if config.Inventory == nil {
		return nil, fmt.Errorf("phonemizer %s needs the aliases of the voicebank", p.id)
	}
	selector := recordedUnits.selector(config.Inventory())
	if len(selector.units) == 0 {
		return nil, fmt.Errorf("voicebank has no aliases in a known notation")
	}
	morae := utterance.Morae
	hints := make([]voicebank.AliasHints, len(morae))
	selector.categories = soundCategories[p.language]
	for start := 0; start < len(morae); {
		if morae[start].Pause {
			start++
			continue
		}
		end := start
		for end < len(morae) && !morae[end].Pause {
			end++
		}
		pieces, err := selector.pieces(selector.adapt(p.sounds(morae[start:end])))
		if err != nil {
			return nil, err
		}
		assignPieces(hints[start:end], morae[start:end], pieces)
		start = end
	}
	return hints, nil
}

const (
	overlapMismatch   = .4
	contextMismatch   = .1
	offglideShare     = .6
	missingStart      = .05
	misplacedStart    = .25
	restartedStart    = .05
	medialAfterVowel  = -.05
	misplacedMedial   = .12
	missingEnd        = .04
	unrecordedCV      = .3
	unrecordedVC      = .08
	unrecordedGlide   = .15
	unrecordedCC      = .05
	unrecordedVV      = .12
	carrierCost       = .15
	carrierVowelShare = .1
	droppedOffglide   = .15
	droppedNasal      = .3
	droppedConsonant  = .1
	absorbedVowel     = .05
	resyllabified     = .15
	repeatedVowel     = .3
	unitCost          = .01
	consonantRelease  = .6
	otherCategory     = .15
)

type unitSelector struct {
	units   []notation.Unit
	sounds  []string
	index   map[string]int
	indexed [][]int
	near    [][]float64
	missing [][]float64
	endings []int
	closing map[string]bool

	categories []string
}

type unitSelectorCache struct {
	sync.Mutex
	suggested       string
	aliases, others []string
	value           *unitSelector
}

var recordedUnits unitSelectorCache

func (c *unitSelectorCache) selector(suggested string, aliases, others []string) unitSelector {
	c.Lock()
	defer c.Unlock()
	if c.value == nil || c.suggested != suggested || !slices.Equal(c.aliases, aliases) || !slices.Equal(c.others, others) {
		c.suggested, c.aliases, c.others = suggested, aliases, others
		c.value = newUnitSelector(notation.Detect(suggested, aliases).Inventory(aliases, others))
	}
	return *c.value
}

func newUnitSelector(units []notation.Unit) *unitSelector {
	s := &unitSelector{units: units, index: map[string]int{}, closing: map[string]bool{}}
	for _, unit := range units {
		ids := make([]int, len(unit.Sounds))
		for i, sound := range unit.Sounds {
			id, ok := s.index[sound]
			if !ok {
				id = len(s.sounds)
				s.index[sound] = id
				s.sounds = append(s.sounds, sound)
			}
			ids[i] = id
		}
		s.indexed = append(s.indexed, ids)
		if last := len(unit.Sounds) - 1; last > 0 && vowelLike(unit.Sounds[last-1]) {
			s.closing[unit.Sounds[last]] = true
		}
		missing := make([]float64, len(unit.Sounds))
		for used := 1; used < len(missing); used++ {
			missing[used] = dropped(unit, used)
		}
		s.missing = append(s.missing, missing)
	}
	for i, unit := range units {
		if unit.End && (unit.Context == len(unit.Sounds) || len(unit.Sounds) == 1) {
			s.endings = append(s.endings, i)
		}
	}
	s.near = make([][]float64, len(s.sounds))
	for i, a := range s.sounds {
		s.near[i] = make([]float64, len(s.sounds))
		for j, b := range s.sounds {
			s.near[i][j] = phonetics.Distance(a, b)
		}
	}
	return s
}

type unitStep struct {
	cost        float64
	unit, first int
	used, last  int
	from, tail  int
}

func (s *unitSelector) pieces(sounds []speechSound) ([]aliasPiece, error) {
	n := len(sounds)
	if n == 0 {
		return nil, nil
	}
	silence := len(s.sounds)
	distance := make([][]float64, n)
	for i, sound := range sounds {
		distance[i] = make([]float64, len(s.sounds))
		for j, target := range s.sounds {
			distance[i][j] = sound.distance(target)
			if phonetics.IsVowel(sound.ipa) && sound.part > 0 {
				distance[i][j] *= offglideShare
			}
			if s.confused(sound, target) {
				distance[i][j] += otherCategory
			}
		}
	}
	best := make([][]unitStep, n+1)
	for i := range best {
		best[i] = make([]unitStep, silence+1)
		for j := range best[i] {
			best[i][j].cost = math.Inf(1)
		}
	}
	best[0][silence] = unitStep{unit: -1}
	for at := 0; at < n; at++ {
		joined, tails := make([]float64, silence), make([]int, silence)
		cheapest, cheapestTail := math.Inf(1), -1
		for tail, step := range best[at] {
			if step.cost < cheapest {
				cheapest, cheapestTail = step.cost, tail
			}
		}
		if cheapestTail < 0 {
			continue
		}
		for next := range joined {
			joined[next], tails[next] = math.Inf(1), -1
			for tail := range silence {
				if cost := best[at][tail].cost + overlapMismatch*s.near[tail][next]; cost < joined[next] {
					joined[next], tails[next] = cost, tail
				}
			}
		}
		for u, unit := range s.units {
			ids := s.indexed[u]
			if unit.Context == len(ids) {
				continue
			}
			if unit.Context == 0 {
				cost := cheapest + s.transition(sounds, at)
				switch {
				case at == 0 && !unit.Start:
					cost += missingStart
				case at > 0 && unit.Start && vowelLike(sounds[at-1].ipa):
					cost += misplacedStart
				case at > 0 && unit.Start:
					cost += restartedStart
				}
				switch {
				case unit.Medial && at > 0 && vowelLike(sounds[at-1].ipa):
					cost += medialAfterVowel
				case unit.Medial:
					cost += misplacedMedial
				}
				s.extend(best, sounds, distance, u, at, at, 0, cost, cheapestTail)
				if at > 0 && !unit.Start && unit.Boundary > 0 && len(ids) > 1 && !phonetics.IsVowel(sounds[at-1].ipa) && !phonetics.IsVowel(unit.Sounds[0]) {
					if cost := joined[ids[0]] + distance[at-1][ids[0]]*overlapMismatch; !math.IsInf(cost, 1) {
						s.extend(best, sounds, distance, u, at, at-1, 1, cost, tails[ids[0]])
					}
				}
				continue
			}
			if at == 0 || unit.Start {
				continue
			}
			context := ids[unit.Context-1]
			cost := joined[context]
			for i := range unit.Context - 1 {
				if source := at - unit.Context + i; source >= 0 {
					cost += contextMismatch * distance[source][ids[i]]
				}
			}
			s.extend(best, sounds, distance, u, at, at-unit.Context, unit.Context, cost, tails[context])
		}
	}
	return s.trace(best, sounds)
}

func (s *unitSelector) confused(sound speechSound, target string) bool {
	if sound.coda || phonetics.IsVowel(sound.ipa) && !sound.nucleus {
		return false
	}
	own := sound.distance(target)
	return slices.ContainsFunc(s.categories, func(other string) bool {
		return phonetics.IsVowel(other) == phonetics.IsVowel(sound.ipa) && phonetics.Distance(other, target) < own-sound.variance-.01
	})
}

func (s *unitSelector) transition(sounds []speechSound, at int) float64 {
	if at == 0 {
		return 0
	}
	left, right := vowelLike(sounds[at-1].ipa), phonetics.IsVowel(sounds[at].ipa)
	switch {
	case left && right:
		return unrecordedVV
	case left:
		return unrecordedVC
	case right:
		return unrecordedCV
	case phonetics.IsGlide(sounds[at].ipa):
		return unrecordedGlide
	}
	return unrecordedCC
}

func (s *unitSelector) extend(best [][]unitStep, sounds []speechSound, distance [][]float64, u, at, first, overlap int, cost float64, tail int) {
	unit, ids := s.units[u], s.indexed[u]
	cost += unit.Penalty + unitCost
	if tail == ids[overlap] && phonetics.IsVowel(unit.Sounds[overlap]) && !sounds[first+overlap].nucleus {
		cost += repeatedVowel
	}
	nuclei := 0
	for used := overlap + 1; used <= len(ids); used++ {
		source := first + used - 1
		if source >= len(sounds) || math.IsInf(cost, 1) {
			return
		}
		cost += distance[source][ids[used-1]]
		offglide := sounds[source].part > 0 && phonetics.IsVowel(sounds[source].ipa)
		if used > 1 && source > 0 && sounds[source-1].moraic && vowelLike(unit.Sounds[used-1]) {
			return
		}
		if (sounds[source].coda || offglide) && used-1 < unit.Boundary {
			cost += resyllabified
		}
		if sounds[source].nucleus {
			if nuclei++; nuclei > 1 || used-1 < unit.Boundary || !phonetics.IsVowel(unit.Sounds[used-1]) {
				return
			}
		}
		end := source + 1
		if unit.End && (used < len(ids) || end < len(sounds)) {
			continue
		}
		total := cost
		if used < len(ids) {
			total += s.missing[u][used]
		}
		step := unitStep{cost: total, unit: u, first: first, used: used, last: end - 1, from: at, tail: tail}
		s.relax(best, end, ids[used-1], step)
		if used == len(ids) && phonetics.IsVowel(unit.Sounds[used-1]) && !unit.End {
			for ; end < len(sounds) && !sounds[end].nucleus && (vowelLike(sounds[end].ipa) || sounds[end].ipa == "ɫ"); end++ {
				step.cost += distance[end][ids[used-1]] + absorbedVowel
				step.last = end
				s.relax(best, end+1, ids[used-1], step)
			}
		}
	}
}

func vowelLike(sound string) bool { return phonetics.IsVowel(sound) || phonetics.IsGlide(sound) }

func (s *unitSelector) relax(best [][]unitStep, end, tail int, step unitStep) {
	if end+1 == len(best) && !s.units[step.unit].End {
		if s.ending(step) < 0 {
			step.cost += missingEnd
		} else {
			step.cost += unitCost
		}
	}
	if step.cost < best[end][tail].cost {
		best[end][tail] = step
	}
}

func dropped(unit notation.Unit, used int) float64 {
	cost := 0.0
	for i, next := range unit.Sounds[used:] {
		last := unit.Sounds[used+i-1]
		switch vowel := vowelLike(next); {
		case !phonetics.IsVowel(last) && vowel:
			cost += carrierCost + carrierVowelShare*phonetics.Distance(next, carrierVowel(last))
		case vowel:
			cost += droppedOffglide
		case phonetics.IsNasal(next):
			cost += droppedNasal
		default:
			cost += droppedConsonant
		}
	}
	return cost
}

func carrierVowel(consonant string) string {
	switch consonant {
	case "ʃ", "ʒ", "tʃ", "dʒ", "ɕ", "tɕ", "dʑ", "ʂ", "tʂ", "dʐ":
		return "i"
	case "p", "b", "b̥", "m", "f", "v":
		return "u"
	case "t", "d", "d̥":
		return "ɤ"
	}
	return "ɨ"
}

func (s *unitSelector) trace(best [][]unitStep, sounds []speechSound) ([]aliasPiece, error) {
	n := len(sounds)
	tail, cost := -1, math.Inf(1)
	for id := range s.sounds {
		if best[n][id].cost < cost {
			tail, cost = id, best[n][id].cost
		}
	}
	if tail < 0 {
		return nil, fmt.Errorf("voicebank has no aliases close to the pronunciation")
	}
	var pieces []aliasPiece
	if step := best[n][tail]; !s.units[step.unit].End {
		if at := s.ending(step); at >= 0 {
			first, last := sounds[n-1].phone, sounds[n-1].end
			piece := aliasPiece{names: s.units[at].Aliases, first: first, boundary: last + 1, last: last, release: true}
			if phonetics.HasBurst(s.sounds[tail]) {
				piece.boundary, piece.part = first, consonantRelease
			}
			pieces = append(pieces, piece)
		}
	}
	for at := n; at > 0; {
		step := best[at][tail]
		pieces = append(pieces, s.piece(step, sounds))
		at, tail = step.from, step.tail
	}
	slices.Reverse(pieces)
	return pieces, nil
}

func (s *unitSelector) ending(step unitStep) int {
	sounds := s.units[step.unit].Sounds[:step.used]
	for _, at := range s.endings {
		if ending := s.units[at].Sounds; len(ending) <= len(sounds) && slices.Equal(ending, sounds[len(sounds)-len(ending):]) {
			return at
		}
	}
	return -1
}

func (s *unitSelector) piece(step unitStep, sounds []speechSound) aliasPiece {
	unit := s.units[step.unit]
	phone := func(i int) speechSound { return sounds[min(len(sounds)-1, max(0, step.first+i))] }
	first, last := phone(0).phone, sounds[step.last].end
	if unit.Boundary > unit.Context {
		first = phone(unit.Context).phone
	}
	piece := aliasPiece{names: unit.Aliases, first: first, boundary: last + 1, last: last, release: unit.End}
	if unit.Boundary < step.used {
		boundary := phone(unit.Boundary)
		piece.boundary, piece.part = boundary.phone, boundary.part
		if piece.part > 0 {
			piece.first = piece.boundary
		}
	}
	return piece
}
