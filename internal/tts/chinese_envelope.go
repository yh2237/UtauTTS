package tts

import (
	"fmt"

	"github.com/yh2237/UtauTTS/internal/acousticmodel"
	"github.com/yh2237/UtauTTS/internal/g2p/zh"
	"github.com/yh2237/UtauTTS/internal/linguistics"
	"github.com/yh2237/UtauTTS/internal/plan"
	"github.com/yh2237/UtauTTS/internal/render"
	"github.com/yh2237/UtauTTS/internal/spectralenvelope"
)

var chineseAdaptationTexts = []string{
	"今天早上我和爸爸一起去公园跑步。",
	"桌子上放着两本旧书和一支铅笔。",
	"她喜欢喝热茶，也常常吃新鲜的水果。",
	"春天的风很暖和，路边的花都开了。",
	"请你把窗户关上，外面下着大雨。",
	"老师让我们用普通话回答这个问题。",
	"他在火车站等了四十分钟才买到票。",
	"女儿正在房间里安静地学习英语。",
	"司机从城市的北边开到了南边。",
	"略微休息之后，我们决定继续往前走。",
	"熊猫最爱吃竹子，每天要睡很久。",
	"远处的群山被云雾遮住，显得特别美。",
}

func (chineseProfile) EnvelopeTarget(cfg Config) (render.EnvelopeTarget, error) {
	model, err := acousticmodel.FromFile(linguistics.LanguageChinese, cfg.AcousticModelPath)
	if err != nil {
		return nil, fmt.Errorf("load acoustic model: %w", err)
	}
	adaptation, err := resolveVoiceAdaptation(cfg, model, chineseAdaptationTexts)
	if err != nil {
		return nil, err
	}
	return func(p *plan.Plan) *spectralenvelope.Target {
		return &spectralenvelope.Target{Track: model.Envelope(chineseAcousticPhones(p), adaptation), Phones: chineseEnvelopePhones(p), Approximate: linguistics.Approximate(p.Phonemizer)}
	}, nil
}

func chineseAcousticPhones(p *plan.Plan) []acousticmodel.Phone {
	tones := zh.SurfaceTones(p.Morae)
	var phones []acousticmodel.Phone
	last := -1
	for _, timing := range p.PhoneTimings {
		mora, start := p.Morae[timing.Position], p.LeadingMarginMS+timing.StartMS
		initial, final := chineseInitialFinal(mora)
		phone := acousticmodel.Phone{Symbol: final, Role: "nucleus", Word: mora.WordIndex, Voiced: true, StartMS: start, EndMS: start + timing.DurationMS}
		if timing.Role == "onset" && initial != "" {
			phone.Symbol, phone.Role, phone.Voiced = initial, "onset", !chineseObstruents[initial]
		} else if last == timing.Position && phones[len(phones)-1].Role == phone.Role {
			phones[len(phones)-1].EndMS = phone.EndMS
			continue
		} else if tones[timing.Position] == 5 || tones[timing.Position] == 0 {
			phone.Stress = 1
		}
		phones, last = append(phones, phone), timing.Position
	}
	return phones
}

func chineseEnvelopePhones(p *plan.Plan) []spectralenvelope.Phone {
	phones := make([]spectralenvelope.Phone, len(p.PhoneTimings))
	for i, timing := range p.PhoneTimings {
		start := p.LeadingMarginMS + timing.StartMS
		phones[i] = spectralenvelope.Phone{StartMS: start, EndMS: start + timing.DurationMS, Manner: spectralenvelope.Vowel, Voiced: true}
		if chineseObstruents[timing.Symbol] {
			phones[i].Manner = spectralenvelope.Recorded
		}
	}
	return phones
}

var chineseObstruents = map[string]bool{
	"b": true, "p": true, "d": true, "t": true, "g": true, "k": true, "f": true, "h": true, "x": true, "s": true, "sh": true,
	"j": true, "q": true, "z": true, "c": true, "zh": true, "ch": true,
}
