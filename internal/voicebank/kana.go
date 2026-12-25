package voicebank

func KanaAliases(kana, previousVowel string, phraseStart bool) []string {
	names := candidateNames(aliasCandidatesWithPolicy(kana, previousVowel, phraseStart, AliasPolicyAuto))
	if !phraseStart {
		names = append(names, "- "+kana)
	}
	return names
}
