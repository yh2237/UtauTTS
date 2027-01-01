package ko

import (
	_ "embed"
	"slices"
	"strings"
	"sync"
)

//go:embed lexicon.txt
var lexiconText string

type lexiconEntry struct {
	reading string
	inner   bool
}

const longestEntry = 8

var lexicon = sync.OnceValue(func() map[string]lexiconEntry {
	entries := map[string]lexiconEntry{}
	for spelling, reading := range tableEntries(lexiconText) {
		spelling, inner := strings.CutPrefix(spelling, "~")
		entries[spelling] = lexiconEntry{reading: reading, inner: inner}
	}
	return entries
})

func tableEntries(text string) map[string]string {
	entries := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		for _, item := range strings.Split(line, ",") {
			if fields := strings.Fields(item); len(fields) == 2 {
				entries[fields[0]] = fields[1]
			}
		}
	}
	return entries
}

func lookup(word []rune, at int, dictionary map[string]string) (length int, reading string) {
	if entry, ok := lexicon()[string(word)+"$"]; ok && at == 0 && dictionary[string(word)] == "" {
		return len(word), entry.reading
	}
	for size := min(len(word)-at, longestEntry); size > 0; size-- {
		spelling := string(word[at : at+size])
		if value := dictionary[spelling]; value != "" && (at == 0 || size > 1) {
			return size, value
		}
		if entry, ok := lexicon()[spelling]; ok && (at == 0 || entry.inner) {
			return size, entry.reading
		}
	}
	return 0, ""
}

func spell(word string, dictionary map[string]string) ([]rune, []syllable) {
	runes := []rune(word)
	result := decomposeAll(word)
	for at := 0; at < len(runes); {
		length, reading := lookup(runes, at, dictionary)
		values := decomposeAll(reading)
		if len(values) == 0 {
			at++
			continue
		}
		for i := range values {
			values[i].fixed = true
		}
		if last, end := result[at+length-1].coda, &values[len(values)-1]; closed[last] == end.coda {
			end.coda = last
		}
		if len(values) != length {
			runes = slices.Replace(runes, at, at+length, []rune(composeAll(values))...)
		}
		result = slices.Replace(result, at, at+length, values...)
		at += len(values)
	}
	return runes, result
}

func words(list string) map[string]bool {
	result := map[string]bool{}
	for _, word := range strings.Fields(list) {
		result[word] = true
	}
	return result
}

var (
	nasalStems = map[string][]string{
		"신": {"다", "던", "습"}, "안": {"고", "던", "습"}, "껴안": nasalEndings, "끌어안": nasalEndings, "떠안": nasalEndings,
		"감": {"고", "다", "던", "습"}, "검": {"고", "다", "던", "습"}, "남": {"고", "다", "던", "습", "지", "게", "겠", "더", "도록", "든"},
		"넘": nasalEndings, "뛰어넘": nasalEndings, "살아남": nasalEndings, "담": nasalEndings, "참": {"다", "던", "습", "지", "겠", "더", "도록", "자"},
		"숨": {"고", "다", "던", "습", "겠", "더", "도록", "자"}, "심": {"고", "다", "던", "습", "겠", "더", "도록", "자"},
		"품": nasalEndings, "뿜": nasalEndings, "내뿜": nasalEndings, "더듬": nasalEndings, "다듬": nasalEndings, "가다듬": nasalEndings,
		"쓰다듬": nasalEndings, "머금": nasalEndings, "서슴": nasalEndings,
	}
	nasalEndings = strings.Fields("고 다 던 습 지 게 겠 더 도록 든 자")
	doubleStems  = words("닮 굶 젊 옮 곪 짊")
	causatives   = strings.Fields("기다 기고 기는 기며 기지 기면 기려 기자 긴 겨 겼 김 길 깁")
	clusterNouns = strings.Fields("닭 흙 칡 까닭 기슭")

	liquidStems = words(`알 살 놀 들 만들 열 팔 울 길 멀 달 돌 풀 틀 걸 불 떨 말 줄 늘 밀 빌 끌 날 힘들 벌 썰 털 물 졸 둥글 흔들 이끌 떠들 거들 기울 시들 부풀 까불 머물 서툴 드물
잠들 물들 병들 깃들 철들 접어들 줄어들 늘어들 뛰어들 스며들 모여들 끼어들 파고들 찾아들 받아들 빠져들 끌어들 곁들 허물 베풀 매달 되살 먹고살 잘살 못살 되돌 떠돌 감돌 맴돌 뒤흔들
쓸 헐 비틀 뒤틀 잇달 저물 아물 여물 맞물 내걸 휩쓸 헝클 어질 모질 거칠 악물 깨물 몰 내몰 치밀 억눌 얼 녹슬 눈멀 떠밀 낯설 뛰놀`)
	liquidEndings = strings.Fields("더 던 든 도록 듯 지 자 죠 게 걸")

	adnominalNouns   = strings.Fields("것 거 걸 건 겁 게 수 데 바 줄 적 듯 지 법 곳")
	adnominalFollows = strings.Fields("있 없 밖 야 예 에 니 라 다 지 데 죠 였 고 면 가 는 도 를 은 이 만 로 조")
	otherNouns       = strings.Fields("바로 바다 바이 적이 적은 수도권 수다 데이 지가 줄이 줄은 줄다 거다란 거리")
	adnominalEndings = strings.Fields("수록 지라도 지언정 진대 세라 뿐더러 걸요 게요 거야 거예 거에 거라 거다 거고 거죠 건데 건가 건지 겁니 것 수있 수없 수도 수는 지는 지도 지를 지가 지요 지에 지만 지니 지다")
	stemCodas        = "ㅆㅄㄶㅀㄵㄻㅎㄾㄿㄲ"
	stemEnds         = strings.Fields("받 먹 같 높 깊 읽 얻 믿 잡 찾 죽 넘 맞 늦 잊 씻 웃 찍 뽑 갚 덮 닫 붙 맡 묻 짧 넓 밝 맑 늙 밟 얇 찢 맺 꽂 쏟 뻗 돋 뜯")
	stemWords        = words("담 심 남 막 적 작 낮 입 들 걸 숨 참 녹 벗 굽 접 업 씹 살아남")

	sinoLiquids = words(`갈 걸 결 골 괄 굴 달 돌 렬 률 멸 몰 밀 발 벌 별 불 살 설 솔 술 슬 실 열 왈 월 율 일 절 졸 질 찰 철 촐 출 칠 탈 팔 필 할 혈 활 휼 힐`)
	sinoFollows = words(`단 달 담 답 당 대 덕 도 독 돈 돌 동 두 둔 득 등 사 삭 산 살 삼 삽 상 색 생 서 석 선 설 섬 섭 성 세 소 속 손 솔 송 쇄 쇠 수 숙 순 술 숭 습 승 시 식 신 실 심 십
자 작 잔 잠 잡 장 재 쟁 저 적 전 절 점 접 정 제 조 족 존 졸 종 좌 죄 주 죽 준 중 즉 증 지 직 진 질 집 징`)
	verbalLiquids = words("할 일 갈 올 살 달 열 팔 절 질 불")
	compoundTails = strings.Fields(`당하 당한 당할 당함 당해 당했 시키 시켜 시킨 시킬 시킴 시켰 시도 시장 시위 시설 시스템 시대 시간 시즌
상품 상담 상태 상황 상승 사업 사고 사건 사실 사회 사용 사면 산업 서비스 선물 성장 세력 세트 센터 소득 소비 소주 소송 손괴 수사 수당 수입 수술 수지 신장 신고
자금 자료 자산 자원 자치 자격 작업 장비 장벽 장치 장애 전망 전쟁 전형 전문 점검 정보 정산 정책 정지 제도 제품 조사 조직 조건 조치 주의 주스 중단 중심 중앙 지급 지방 지도 지역 지원 지표 지수 진단 집회 집단 집중
단속 단체 단계 담당 대비 대책 대회 대상 대응 대통령 도로 도시 동의 동향`)
	nativeLiquids = words("서울 마을 오늘 하늘 겨울 가을 얼굴 이틀 사흘 나흘 열흘 비늘 바늘 그늘 구슬 이슬 거울 저울 방울 여울 고을 노을 시골 개울 호텔 메달 모델 스물 정말 눈물")

	uiNouns     = words(`주의 회의 강의 동의 합의 논의 협의 정의 문의 결의 유의 예의 거의 제의 건의 항의 심의 상의 하의 창의 열의 성의 호의 적의 모의 토의 질의 발의 편의 수의 고의 본의 임의 선의 악의 이의 명의 한의 내의 탈의 전의 경의 무의 사의 불의 자의 민의 대의 진의 의의 양의`)
	uiCompounds = strings.Fields("주의 회의 협의 논의 강의 예의 주치의 전문의 개업의")

	tenseSuffixes = map[rune]map[string]bool{
		'권': {},
		'죄': words("범죄 사죄 무죄 유죄 단죄 면죄 속죄 원죄 중죄 경죄"),
		'증': words("영수증 기증 검증 인증 보증 반증 고증 논증"),
		'병': words("유리병 화염병 보온병 간호병 의무병 운전병 지원병 저격병 경비병 행정병"),
		'성': words("여성 남성 감성 지성 이성 개성 장성 찬성 구성 완성 양성 형성 조성 편성 작성 결성 합성 생성 음성 화성 토성 금성 수성 행성 위성 육성 정성 무성 달성 혜성 왕성 칠성"),
		'법': words("방법 사법 마법 위법 무법 입법 탈법 합법 지법"),
		'과': words("효과 결과 사과 초과 여과 투과 부과 통과 경과"),
	}

	stationExceptions = strings.Fields("통역 번역 면역 권역 영역 광역 전역 병역 용역 현역 성역 방역 반역 음역 검역 공역")
	useExceptions     = strings.Fields("활용 작용 적용 신용 실용 운용 악용 남용 식용 인용 통용 등용 착용 복용 혼용 겸용 범용 관용 병용 상용 공용 준용 원용 중용 전용 응용 허용 내용 포용 수용 무용 미용 임용")
	numeralSyllables  = words("십 백 천 만 억 조")
	nativeTens        = words("열 스물 서른 마흔 쉰 예순 일흔 여든 아흔")

	nasalSuffixes = words("란 량 력 령 론 료 례 로 류 률 련")
	liquidWords   = strings.Fields(`관리 논리 분류 관련 훈련 신뢰 연락 인류 권력 전력 진리 원리 편리 분리 난로 언론 한류 인력 원료 진료 반란 혼란 곤란 산림 관례 연령 단련 시련 윤리 전류 원래 본래 근래 난류 근로 선로 완료 반려
분량 수련 연루 산란 문란 찬란 환류 순례 전략 간략 권리 변론 만료 난리 판례 전례 원로 진로 민란 연료 교란`)

	nativeCounters = strings.Fields("개 살 시 시간 번 번째 배 가지 달 병 장 대 자루 권 그루 조각 잔 군데 단계 도 점 줄")
	sinoCounters   = strings.Fields("세 세기 시 점 조 종 주 주년 주일 단계 장 등 도 단지")
)

func alter(word []rune, s []syllable) {
	for i := 0; i+1 < len(s); i++ {
		a, b := &s[i], &s[i+1]
		if a.fixed && b.fixed {
			continue
		}
		stem, rest := string(word[:i+1]), string(word[i+1:])
		switch {
		case a.coda == 'ㄺ' && b.onset == 'ㄱ' && !endsWithAny(stem, clusterNouns):
			a.coda, b.onset = 'ㄹ', 'ㄲ'
		case word[i] == '밟' && !strings.ContainsRune("ㅇㅎ", b.onset), word[i] == '넓' && startsWithAny(rest, []string{"적", "죽", "둥"}):
			a.coda = 'ㅂ'
		case word[i] == '덟' && b.onset != 'ㅇ':
			a.coda = 'ㄹ'
		case tenses(word, i, a.coda):
			b.onset = tense(b.onset)
		case a.coda == 'ㄴ' && b.onset == 'ㄹ' && i > 0 && nasalSuffixes[string(word[i+1])] && !startsWithAny(string(word[i:]), liquidWords),
			a.coda != 0 && b.onset == 'ㅇ' && insertsN(word, i):
			b.onset = 'ㄴ'
		case word[i+1] == '없' && a.coda != 0:
			a.coda = closed[a.coda]
		}
	}
	for i, r := range word {
		if r != '의' || i == 0 || s[i].fixed {
			continue
		}
		s[i].vowel = 'ㅣ'
		if i+1 == len(word) && !(i == 1 && uiNouns[string(word)]) && !(i > 1 && endsWithAny(string(word), uiCompounds)) {
			s[i].vowel = 'ㅔ'
		}
	}
}

func tenses(word []rune, i int, coda rune) bool {
	stem, rest := string(word[:i+1]), string(word[i+1:])
	switch {
	case (coda == 'ㄴ' || coda == 'ㅁ') && startsWithAny(rest, nasalStems[stem]):
		return !startsWithAny(rest, []string{"다르", "다른", "다름", "다를", "다릅", "달라", "달랐"})
	case coda == 'ㄻ' && doubleStems[string(word[i])]:
		return !startsWithAny(rest, causatives)
	case tenseSuffix(word, i+1, coda), word[i+1] == '빛' && coda != 0:
		return true
	}
	return coda == 'ㄹ' && tensesAfterLiquid(word, i)
}

func tensesAfterLiquid(word []rune, i int) bool {
	stem, rest := string(word[:i+1]), string(word[i+1:])
	here, next := string(word[i]), string(word[i+1])
	if nativeLiquids[stem] || liquidStems[stem] && startsWithAny(rest, liquidEndings) {
		return false
	}
	noun := i > 0 && sinoLiquids[here] && !verbalLiquids[here]
	if !noun && (startsWithAny(rest, adnominalEndings) || rest == "걸" || rest == "게" || rest == "지") {
		return true
	}
	if i > 0 && startsWithAny(rest, compoundTails) || next == "도" && particleEnd(word[i+1:]) {
		return false
	}
	return strings.ContainsRune("ㄷㅅㅈ", decompose(word[i+1]).onset) && sinoLiquids[here] && sinoFollows[next]
}

func tenseSuffix(word []rune, at int, coda rune) bool {
	exceptions, ok := tenseSuffixes[word[at]]
	if !ok || at < 2 || !particleEnd(word[at+1:]) || word[at] == '과' && (coda != 0 || at+1 < len(word) && word[at+1] == '이') {
		return false
	}
	return !exceptions[string(word[at-1:at+1])] && !exceptions[string(word[:at+1])]
}

func insertsN(word []rune, i int) bool {
	stem, rest := string(word[:i+1]), string(word[i+1:])
	switch {
	case i > 0 && word[i+1] == '역' && particleEnd(word[i+2:]):
		return !startsWithAny(string(word[i:]), stationExceptions)
	case i > 0 && word[i+1] == '용' && particleEnd(word[i+2:]):
		return !startsWithAny(string(word[i:]), useExceptions)
	case word[i+1] == '육' && numeralSyllables[string(word[i])], i > 0 && strings.HasPrefix(rest, "여행"):
		return true
	}
	return nativeTens[stem] && startsWithAny(rest, []string{"여섯", "일곱", "여덟"})
}

var particles = strings.Fields("도 들 조차 대로 이 은 을 의 로 만 부터 까지 에 마다 보다 처럼 만큼 으로 뿐 입니")

func particleEnd(rest []rune) bool {
	return len(rest) == 0 || startsWithAny(string(rest), particles) || len(rest) <= 2 && strings.ContainsRune("는가를와과서", rest[0])
}

func tense(onset rune) rune {
	if value := tensed[onset]; value != 0 {
		return value
	}
	return onset
}

func startsWithAny(text string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(text, prefix) })
}

func endsWithAny(text string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool { return strings.HasSuffix(text, suffix) })
}

func alterNext(previous, next string, s []syllable) {
	if adnominal(previous) && dependentNoun(next) || takesTenseCounter(previous, next) {
		s[0].onset = tense(s[0].onset)
	}
}

func adnominal(word string) bool {
	runes := []rune(word)
	last := runes[len(runes)-1]
	if decompose(last).coda != 'ㄹ' || last == '를' || nativeLiquids[word] {
		return false
	}
	if last != '을' {
		return true
	}
	if len(runes) == 1 {
		return false
	}
	stem := string(runes[:len(runes)-1])
	coda := decompose(runes[len(runes)-2]).coda
	return coda == 0 || strings.ContainsRune(stemCodas, coda) || endsWithAny(stem, stemEnds) || stemWords[stem]
}

func dependentNoun(word string) bool {
	runes := []rune(word)
	if strings.HasPrefix(word, "정도") {
		return true
	}
	return startsWithAny(word, adnominalNouns) && (len(runes) == 1 || startsWithAny(string(runes[1:]), adnominalFollows)) && !startsWithAny(word, otherNouns)
}

func takesTenseCounter(number, word string) bool {
	counters := sinoCounters
	switch {
	case number == "열" || strings.HasSuffix(number, "여덟"):
		counters = nativeCounters
	case strings.Trim(number, "영공일이삼사오육칠팔구십백천만억조") != "" || number == "일" || !endsWithAny(number, []string{"일", "칠", "팔"}):
		return false
	}
	return slices.ContainsFunc(counters, func(counter string) bool {
		rest, ok := strings.CutPrefix(word, counter)
		return ok && particleEnd([]rune(rest))
	})
}
