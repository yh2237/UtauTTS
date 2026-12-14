package midi

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

const DefaultTone = "C4"

func Frequency(n int) float64 { return 440 * math.Pow(2, float64(n-69)/12) }

func Name(n int) string {
	if n < 0 || n > 127 {
		return ""
	}
	names := [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	return names[n%12] + strconv.Itoa(n/12-1)
}

func Parse(tone string) (int, error) {
	tone = strings.TrimSpace(tone)
	if number, err := strconv.Atoi(tone); err == nil {
		if number < 0 || number > 127 {
			return 0, fmt.Errorf("midi note %d out of range", number)
		}
		return number, nil
	}
	return ParseName(tone)
}

func ParseName(tone string) (int, error) {
	tone = strings.TrimSpace(tone)
	if len(tone) < 2 {
		return 0, fmt.Errorf("expected note name like C4")
	}
	letter := strings.ToUpper(tone[:1])
	semitone, ok := midiSemitones[letter]
	if !ok {
		return 0, fmt.Errorf("unknown note letter %q", letter)
	}
	rest := tone[1:]
	switch {
	case strings.HasPrefix(rest, "#"):
		semitone++
		rest = rest[1:]
	case strings.HasPrefix(rest, "b"), strings.HasPrefix(rest, "B"):
		semitone--
		rest = rest[1:]
	}
	octave, err := strconv.ParseInt(rest, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("invalid octave in %q", tone)
	}
	midi := (int(octave)+1)*12 + semitone
	if midi < 0 || midi > 127 {
		return 0, fmt.Errorf("note %q out of MIDI range", tone)
	}
	return midi, nil
}

var midiSemitones = map[string]int{
	"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11,
}
