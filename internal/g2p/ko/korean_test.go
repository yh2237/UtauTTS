package ko

import (
	"strings"
	"testing"

	"github.com/yh2237/UtauTTS/internal/linguistics"
)

func checkReadings(t *testing.T, cases map[string]string) {
	t.Helper()
	for text, want := range cases {
		if got, err := Reading(text, nil); err != nil || got != want {
			t.Errorf("Reading(%q) = %q, %v; want %q", text, got, err, want)
		}
	}
}

func TestReadingFollowsStandardPronunciation(t *testing.T) {
	checkReadings(t, map[string]string{
		"닦다": "닥따", "앉다": "안따", "여덟": "여덜", "없다": "업따", "밟다": "밥따", "넓죽하다": "넙쭈카다", "맑게": "말께", "닭": "닥", "삶": "삼",
		"놓고": "노코", "않던": "안턴", "각하": "가카", "맏형": "마텽", "닿소": "다쏘", "쌓네": "싼네", "낳은": "나은", "싫어도": "시러도",
		"옷이": "오시", "앉아": "안자", "넋이": "넉씨", "값을": "갑쓸", "맛없다": "마덥따", "값어치": "가버치", "디귿이": "디그시",
		"굳이": "구지", "밭이": "바치", "굳히다": "구치다", "먹는": "멍는", "밥물": "밤물", "담력": "담녁", "강릉": "강능", "막론": "망논", "협력": "혐녁",
		"난로": "날로", "신라": "실라", "칼날": "칼랄", "의견란": "의견난", "생산량": "생산냥",
		"국밥": "국빱", "신고": "신고", "껴안다": "껴안따", "닮고": "담꼬", "넓게": "널께", "갈등": "갈뜽", "할걸": "할껄", "문고리": "문꼬리", "강가": "강까",
		"솜이불": "솜니불", "꽃잎": "꼰닙", "색연필": "생년필", "서울역": "서울력", "송별연": "송벼련",
		"져": "저", "시계": "시게", "희망": "히망", "주의": "주이", "우리의": "우리에", "의사": "의사",
	})
}

func TestReadingAcrossWords(t *testing.T) {
	checkReadings(t, map[string]string{
		"할 수 있다":  "할 쑤 읻따",
		"먹을 것이다":  "머글 꺼시다",
		"비용을 줄이고": "비용을 주리고",
		"책 넣는다":   "챙 넌는다",
		"밥, 먹는다":  "밥 , 멍는다",
	})
}

func TestReadingNumbers(t *testing.T) {
	checkReadings(t, map[string]string{
		"2013년 6월 10일":  "이천십쌈년 유월 시빌",
		"오후 3시 25분":     "오후 세 시 이시보분",
		"5명이 20개":       "다선 명이 스무 개",
		"17,500마일":      "만 칠처노뱅 마일",
		"500만 명":        "오뱅만 명",
		"0.5%":          "영쩌모 퍼센트",
		"3~4명":          "세세서 네 명",
		"5-3으로 이겼다":     "오 대 사므로 이겯따",
		"010-1234-5678": "공일공 이리삼사 오육칠팔",
		"3분의 2":         "삼부네 이",
		"$10":           "십 딸러",
		"10$":           "십 딸러",
		"100km/h":       "시속 빽 킬로미터",
		"제2차":           "제이차",
		"1번째":           "첟 뻔째",
	})
}

func TestReadingLatin(t *testing.T) {
	checkReadings(t, map[string]string{
		"CCTV와 AI":  "씨씨티비와 에이아이",
		"Google":    "구글",
		"K-pop MP3": "케이팝 엠피쓰리",
		"strike":    "스트라이크",
		"café":      "카페",
		"H5N1":      "에이치오에닐",
	})
	for spelling, want := range map[string]string{"cat": "캣", "cape": "케이프", "jazz": "재즈", "film": "필름", "slide": "슬라이드", "swing": "스윙", "onion": "어니언", "apple": "애플", "flash": "플래시"} {
		if got := Normalize(spelling); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", spelling, got, want)
		}
	}
}

func TestReadingUsesDictionary(t *testing.T) {
	dictionary := map[string]string{"utautts": "우타우 티티에스", "김밥": "김밥"}
	if got, err := Reading("UtauTTS로 김밥을 말해요", dictionary); err != nil || got != "우타우 티티에스로 김바블 말해요" {
		t.Errorf("%q %v", got, err)
	}
}

func phones(t *testing.T, text, reading string) string {
	t.Helper()
	u, err := Parse(text, reading, nil)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, mora := range u.Morae {
		if mora.Pause {
			b.WriteString("| ")
		}
		for _, phone := range mora.Phones {
			b.WriteString(phone.Symbol + " ")
		}
	}
	return strings.TrimSpace(b.String())
}

func TestPhones(t *testing.T) {
	for text, want := range map[string]string{
		"안녕하세요":   "a n n j ʌ ŋ h a s e j o",
		"감기":      "k a m ɡ i",
		"시계":      "ɕ i ɡ e",
		"빨리":      "p͈ a l l i",
		"한국, 사람":  "h a n ɡ u k̚ | s a ɾ a m",
		"옷 안":     "o d a n",
		"우리 가족":   "u ɾ i k a dʑ o k̚",
		"좋은 것도":   "tɕ o ɯ n ɡ ʌ t̚ t͈ o",
		"한 달":     "h a n d a l",
		"못 하다":    "m o tʰ a d a",
		"의사":      "ɰ i s a",
		"쏘다":      "s͈ o d a",
		"챙 넌는다 쫌": "tɕʰ e ŋ n ʌ n n ɯ n d a tɕ͈ o m",
	} {
		if got := phones(t, text, ""); got != want {
			t.Errorf("phones(%q) = %q, want %q", text, got, want)
		}
	}
	if got := phones(t, "無視", "안녕"); got != "a n n j ʌ ŋ" {
		t.Errorf("explicit reading: %q", got)
	}
}

func TestParseRejectsInvalidReading(t *testing.T) {
	for _, reading := range []string{"abc", ",", "안녕a"} {
		if u, err := Parse("", reading, nil); err == nil {
			t.Errorf("Parse(%q) = %+v", reading, u)
		}
	}
	if u, err := Parse("안녕. 가자!", "", nil); err != nil || u.Language != linguistics.LanguageKorean || len(u.Morae) != 5 || !u.Morae[2].Pause || u.Morae[3].WordIndex == u.Morae[1].WordIndex {
		t.Errorf("%+v %v", u, err)
	}
}
