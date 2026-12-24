package phoneprosody

import "math"

const audiblePauseMS = 50.0

func (s Sentence) features(withPauses bool) []float32 {
	phones := s.Phones
	result := make([]float32, len(phones)*pauseFeatures)
	row := func(i int) []float32 { return result[i*pauseFeatures : (i+1)*pauseFeatures] }
	for start := 0; start < len(phones); {
		if phones[start].Pause {
			row(start)[0] = 1
			if withPauses {
				row(start)[21] = float32(math.Log1p(max(0, phones[start].lengthMS()) / 100))
			}
			start++
			continue
		}
		end, vowels, lastVowel := start, 0, -1
		interrogative := false
		for ; end < len(phones) && !phones[end].Pause; end++ {
			if phones[end].Role == "nucleus" {
				vowels, lastVowel = vowels+1, end
			}
			interrogative = interrogative || end < start+4 && phones[end].Interrogative
		}
		if lastVowel < 0 {
			lastVowel = end
		}
		last := end == len(phones)
		silent := withPauses && (last || phones[end].lengthMS() > audiblePauseMS)
		before := 0
		for i := start; i < end; i++ {
			phone, f := phones[i], row(i)
			vowel := phone.Role == "nucleus"
			after := vowels - before
			if vowel {
				after--
			}
			for index, value := range [pauseFeatures]bool{
				1: vowel, 2: phone.Role == "onset", 3: phone.Role == "coda",
				4: vowel && phone.Stress == 1, 5: vowel && phone.Stress == 2, 6: phone.Function,
				7: i == start || phones[i-1].Word != phone.Word, 8: i+1 == end || phones[i+1].Word != phone.Word,
				9: i >= lastVowel, 10: i >= lastVowel && last,
				15: s.Question && last && !interrogative, 16: s.Question && last && interrogative, 17: s.Exclaim,
				18: phone.Mark == ",", 19: phone.Mark == "." || phone.Mark == "?" || phone.Mark == "!", 20: phone.Mark == ";" || phone.Mark == ":",
				21: silent, 23: phone.Interrogative,
			} {
				if value {
					f[index] = 1
				}
			}
			f[12] = float32(math.Log1p(float64(before)) / 2)
			f[13] = float32(math.Log1p(float64(after)) / 2)
			f[14] = float32(math.Log1p(float64(vowels)) / 3)
			if vowel {
				before++
			}
		}
		for first := start; first < end; {
			next, count := first, 0
			for ; next < end && phones[next].Word == phones[first].Word; next++ {
				if phones[next].Role == "nucleus" {
					count++
				}
			}
			for ; first < next; first++ {
				row(first)[22] = float32(count) / 4
			}
		}
		start = end
	}
	return result
}
