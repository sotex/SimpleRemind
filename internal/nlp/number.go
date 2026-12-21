package nlp

import (
	"strconv"
	"strings"
)

// digitCN maps a Chinese digit to its value. Several words mean two:
// 二 and 两 are both heard in speech.
var digitCN = map[rune]int{
	'零': 0, '〇': 0, '一': 1, '二': 2, '两': 2, '三': 3, '四': 4,
	'五': 5, '六': 6, '七': 7, '八': 8, '九': 9,
}

// number reads a number written in Arabic or Chinese digits, up to
// ninety-nine: "15", "十五", "二十", "二十三". A bare "十" is ten.
func number(text string) (int, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false
	}
	if n, err := strconv.Atoi(text); err == nil {
		return n, true
	}
	runes := []rune(text)
	if len(runes) == 1 {
		if runes[0] == '十' {
			return 10, true
		}
		n, ok := digitCN[runes[0]]
		return n, ok
	}
	// A tens digit, 十, and an optional ones digit: 二十, 二十三, 十五.
	// The index is into runes, not bytes: a Chinese digit takes three
	// bytes, and slicing runes with a byte index never shortens the
	// text, which would recurse forever.
	at := -1
	for i, r := range runes {
		if r == '十' {
			at = i
			break
		}
	}
	if at < 0 {
		// A plain run of digits such as 一二 (rare, but harmless).
		n := 0
		for _, r := range runes {
			d, ok := digitCN[r]
			if !ok {
				return 0, false
			}
			n = n*10 + d
		}
		return n, true
	}
	high, low := 1, 0
	if at > 0 {
		h, ok := number(string(runes[:at]))
		if !ok {
			return 0, false
		}
		high = h
	}
	if at+1 < len(runes) {
		l, ok := number(string(runes[at+1:]))
		if !ok {
			return 0, false
		}
		low = l
	}
	return high*10 + low, true
}

// minuteWord reads a minute written after 点: "半" is thirty minutes,
// "三" is three, "十五" is fifteen, "三十分" is thirty.
func minuteWord(text string) (int, bool) {
	text = strings.TrimSuffix(strings.TrimSpace(text), "分")
	if text == "" {
		return 0, true
	}
	if text == "半" {
		return 30, true
	}
	return number(text)
}

// lunarMonthWord reads a lunar month: 正 is the first month, 冬 the
// eleventh, 腊 the twelfth.
func lunarMonthWord(text string) (int, bool) {
	switch text {
	case "正":
		return 1, true
	case "冬":
		return 11, true
	case "腊":
		return 12, true
	}
	return number(text)
}
