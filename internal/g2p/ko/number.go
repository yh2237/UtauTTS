package ko

import (
	"slices"
	"strconv"
	"strings"
)

var (
	sinoDigits  = []rune("영일이삼사오육칠팔구")
	nativeUnits = strings.Fields("하나 둘 셋 넷 다섯 여섯 일곱 여덟 아홉")
	nativeForms = strings.Fields("한 두 세 네 다섯 여섯 일곱 여덟 아홉")
	nativeTenth = strings.Fields("열 스물 서른 마흔 쉰 예순 일흔 여든 아흔")
)

func digitwise(digits string) string {
	var b strings.Builder
	for _, r := range digits {
		if r == '0' {
			b.WriteRune('공')
		} else if r >= '1' && r <= '9' {
			b.WriteRune(sinoDigits[r-'0'])
		}
	}
	return b.String()
}

func sinoNumber(digits string) string {
	n, err := strconv.ParseUint(digits, 10, 64)
	if err != nil || n >= 1e16 || len(digits) > 1 && digits[0] == '0' {
		return digitwise(digits)
	}
	if n == 0 {
		return "영"
	}
	var groups []string
	for i := 0; n > 0; i, n = i+1, n/10000 {
		group := n % 10000
		if group == 0 {
			continue
		}
		value := belowMan(group)
		if i == 1 && group == 1 && n < 10000 {
			value = ""
		}
		groups = append(groups, value+[]string{"", "만", "억", "조"}[i])
	}
	slices.Reverse(groups)
	return strings.Join(groups, " ")
}

func belowMan(n uint64) string {
	var b strings.Builder
	for _, unit := range []struct {
		value uint64
		name  string
	}{{1000, "천"}, {100, "백"}, {10, "십"}, {1, ""}} {
		digit := n / unit.value % 10
		if digit == 0 {
			continue
		}
		if digit > 1 || unit.value == 1 {
			b.WriteRune(sinoDigits[digit])
		}
		b.WriteString(unit.name)
	}
	return b.String()
}

func nativeNumber(n int, count bool) string {
	result := ""
	if n >= 10 {
		result = nativeTenth[n/10-1]
		if n == 20 && count {
			return "스무"
		}
	}
	if n%10 > 0 {
		if count {
			return result + nativeForms[n%10-1]
		}
		return result + nativeUnits[n%10-1]
	}
	return result
}

type counter struct {
	name  string
	limit int
}

var counters = func() []counter {
	var list []counter
	add := func(limit int, names string) {
		for _, name := range strings.Fields(names) {
			list = append(list, counter{name, limit})
		}
	}
	add(100, "명 살 개 마리 사람 가지 번째 곳 군데 켤레 송이 그루 자루 채 척 벌 쌍 잔 병 권 장 그릇 컵 봉지 상자 달")
	add(21, "시간 배 번 건 편 통 줄 판 골 차례 바퀴 걸음 대 팀 조각 방울 마디")
	add(13, "시")
	add(0, `개월 개국 개년 개사 개소 대륙 대양 시즌 시시 번지 번길 장관 장애 달러 통신 병동 건물 골드 편성 명령 판매 판결 배럴 채널 척도 권역 권리 줄기 대학 대회 대통령 팀장
퍼센트 년 월 일 분 초 원 층 세 위 차 회 호 도 등 급 점 인 주 조 종 석 평 류 부 학년 세기 주년 주일 단계 세대 인분 박 군 국 호선 호기 교시 월호 차원 차선 관왕 연승 연패`)
	slices.SortStableFunc(list, func(a, b counter) int { return len(b.name) - len(a.name) })
	return list
}()

func findCounter(text string) (counter, bool) {
	for _, c := range counters {
		if strings.HasPrefix(text, c.name) {
			return c, true
		}
	}
	return counter{}, false
}
