package voicebank

type PhoneSpan struct {
	First, Boundary, Last int
	Release               bool    `json:",omitempty"`
	Part                  float64 `json:",omitempty"`
}

// AliasHintsは音素列から波形合成の原音選択へ渡すUTAUエイリアス候補。
type AliasHints struct {
	Main                 []string
	MainKinds            []string
	Transition           []string
	TransitionBeforeNote bool       `json:",omitempty"`
	Onsets               [][]string `json:",omitempty"`
	Endings              [][]string
	EndingPhones         [][]string `json:",omitempty"`
	MainFirstAvailable   bool       `json:",omitempty"`
	Covered              bool       `json:",omitempty"`

	MainSpans       []PhoneSpan   `json:",omitempty"`
	TransitionSpans []PhoneSpan   `json:",omitempty"`
	OnsetSpans      [][]PhoneSpan `json:",omitempty"`
	EndingSpans     [][]PhoneSpan `json:",omitempty"`
}

// Emptyはエイリアス候補が何も設定されていないかを返す。
func (a AliasHints) Empty() bool {
	return len(a.Main) == 0 && len(a.MainKinds) == 0 && len(a.Transition) == 0 &&
		len(a.Endings) == 0 && len(a.EndingPhones) == 0
}

type AliasConfig struct {
	Vowels       map[string]string
	Consonants   map[string]string
	Replacements map[string]string
	Endings      []string
	Has          func(alias string) bool
	Inventory    func() (phonemizer string, aliases, others []string)
}
