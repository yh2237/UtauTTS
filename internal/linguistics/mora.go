package linguistics

type Mora struct {
	Language      string  `json:",omitempty"`
	WordIndex     int     `json:",omitempty"`
	WordEnd       bool    `json:",omitempty"`
	SourceText    string  `json:",omitempty"`
	Phones        []Phone `json:",omitempty"`
	Text          string
	Consonant     string
	Vowel         string
	Pause         bool
	PauseKind     string `json:",omitempty"`
	Stress        int
	StressKnown   bool `json:",omitempty"`
	Tone          int
	DurationScale float64
}

func (m Mora) LengthScale() float64 {
	switch {
	case m.DurationScale > 0:
		return m.DurationScale
	case m.Vowel == "n":
		return 0.9
	case m.Text == "ー":
		return 1.2
	}
	return 1
}

func (m Mora) SingleConsonant() bool {
	return m.Vowel == "" && len(m.Phones) == 1 && m.Phones[0].Role != "nucleus"
}

func (m Mora) CodaConsonant() bool {
	return m.SingleConsonant() && m.Phones[0].Role == "coda"
}

// Phoneはモーラや音節の内部の音素区分を表す。
type Phone struct {
	Symbol string
	Role   string
}

const (
	PauseKindComma    = "comma"
	PauseKindPeriod   = "period"
	PauseKindQuestion = "question"
	PauseKindEllipsis = "ellipsis"
	PauseKindSpace    = "space"
	PauseKindBracket  = "bracket"
	PauseKindOther    = "other"
)

// Utteranceは言語解析が返す発話全体の中間表現。
type Utterance struct {
	Language   string
	Phonemizer string
	Text       string
	Reading    string
	Morae      []Mora
}
