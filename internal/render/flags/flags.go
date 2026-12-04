// Package flagsはUTAU互換のフラグ文字列を検証・結合・解釈する。
package flags

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// Entryは構造化されたフラグ1要素（例: key="g", raw_value="-5", value=-5, has_value=true）。
type Entry struct {
	Key      string `json:"key"`
	Value    int    `json:"value,omitempty"`
	RawValue string `json:"raw_value,omitempty"`
	HasValue bool   `json:"has_value"`
}

func (e Entry) String() string {
	if !e.HasValue {
		return e.Key
	}
	if e.RawValue != "" {
		return e.Key + e.RawValue
	}
	return e.Key + strconv.Itoa(e.Value)
}

type FlagSet struct {
	Entries []Entry `json:"entries"`
}

func (fs FlagSet) IsEmpty() bool {
	return len(fs.Entries) == 0
}

func (fs FlagSet) String() string {
	if len(fs.Entries) == 0 {
		return ""
	}
	var b strings.Builder
	for _, entry := range fs.Entries {
		b.WriteString(entry.String())
	}
	return b.String()
}

func (fs FlagSet) Get(key string) (Entry, bool) {
	for i := len(fs.Entries) - 1; i >= 0; i-- {
		if fs.Entries[i].Key == key {
			return fs.Entries[i], true
		}
	}
	return Entry{}, false
}

// Validateはフラグ文字列がUTAUの構文の文字（英字・数字・+・-・.）だけでできていることを確かめる。
// フラグはリサンプラーのコマンドラインにそのまま渡るので、ほかの文字は通さない。
func Validate(raw string) error {
	for _, r := range raw {
		if !allowedRune(r) {
			return fmt.Errorf("flags may contain only letters, digits, '+', '-' and '.', got %q", r)
		}
	}
	return nil
}

func Normalize(raw string) (string, error) {
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, raw)
	if err := Validate(cleaned); err != nil {
		return "", err
	}
	return cleaned, nil
}

func allowedRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.'
}

// 既定の複数文字フラグ接頭辞（descriptors未指定時・未知キーのフォールバック用）。
var defaultMultiCharKeys = []string{
	"ebs", "eba", "gws", "gwa", "vfw", "vfp",
	"Mt", "Mb", "Mo", "Mr", "Me", "Md", "Mc", "Ms", "Mm", "Mp",
	"MT", "MB", "MO", "ME", "MD", "MC", "MG", "MN", "MV",
	"He", "Hb", "Ht", "Ho", "Hv", "Hg", "HG",
	"VO", "eb", "gw", "vf", "gt", "lt", "st", "fe",
}

// ParseWithDescriptorsは有効なDescriptor一覧を優先してUTAUフラグ文字列を構造化する。
// Descriptorに存在する接頭辞を最長一致で優先するため、
// YAMLの独自2文字フラグ（例: M1M2）や、eb非対応リサンプラーでの e+b10 を正しく分離できる。
func ParseWithDescriptors(raw string, descriptors []Descriptor) FlagSet {
	s := strings.TrimSpace(raw)
	if s == "" {
		return FlagSet{}
	}
	descKeys := collectDescriptorKeys(descriptors)
	var entries []Entry
	for i := 0; i < len(s); {
		key, next := matchKeyWithDescriptors(s, i, descKeys)
		i = next
		valStart := i
		if i < len(s) && (s[i] == '+' || s[i] == '-') && i+1 < len(s) && isDigit(s[i+1]) {
			i++
		}
		digitStart := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		entry := Entry{Key: key}
		if i > digitStart {
			entry.RawValue = s[valStart:i]
			entry.Value = parseValue(entry.RawValue)
			entry.HasValue = true
		}
		entries = append(entries, entry)
	}
	return FlagSet{Entries: entries}
}

// parseValueは数字の並びを整数にする。桁あふれはint32の端に寄せる（値なしのフラグにはしない）。
func parseValue(raw string) int {
	parsed, err := strconv.ParseInt(raw, 10, 32)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		return 0
	}
	return int(parsed)
}

// Parseは既定の接頭辞表を使ってUTAUフラグ文字列をトークン列に分解する。
func Parse(raw string) []Entry {
	return ParseWithDescriptors(raw, nil).Entries
}

// MergeSetsは複数レイヤーのFlagSetを左から右（上書き優先）へ結合する。
// descriptorsが与えられた場合、同じエイリアス群のキーも後勝ちで置換する。
func MergeSets(descriptors []Descriptor, sets ...FlagSet) FlagSet {
	groupOf := make(map[string]string, len(descriptors)*2)
	for _, d := range descriptors {
		if d.Flag == "" {
			continue
		}
		for _, key := range d.Keys() {
			if key != "" {
				groupOf[key] = d.Flag
			}
		}
	}
	canonical := func(key string) string {
		if g, ok := groupOf[key]; ok {
			return g
		}
		return key
	}

	var result []Entry
	indexByGroup := make(map[string]int)
	for _, set := range sets {
		for _, entry := range set.Entries {
			if entry.Key == "" {
				continue
			}
			g := canonical(entry.Key)
			if idx, exists := indexByGroup[g]; exists {
				result[idx] = entry
				continue
			}
			indexByGroup[g] = len(result)
			result = append(result, entry)
		}
	}
	return FlagSet{Entries: result}
}

func MergeWithDescriptors(descriptors []Descriptor, layers ...string) string {
	var sets []FlagSet
	for _, raw := range layers {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		sets = append(sets, ParseWithDescriptors(trimmed, descriptors))
	}
	if len(sets) == 0 {
		return ""
	}
	if len(sets) == 1 {
		return sets[0].String()
	}
	return MergeSets(descriptors, sets...).String()
}

// MergeUnitは発話のフラグにユニットのフラグを重ねる。発話全体にだけ効くフラグは、ユニットからは変えない。
func MergeUnit(descriptors []Descriptor, utterance, unit string) string {
	unit = strings.TrimSpace(unit)
	if unit == "" {
		return MergeWithDescriptors(descriptors, utterance)
	}
	phrase := make(map[string]bool)
	for _, d := range descriptors {
		if d.Scope == ScopePhrase {
			for _, key := range d.Keys() {
				phrase[key] = true
			}
		}
	}
	var unitSet FlagSet
	for _, entry := range ParseWithDescriptors(unit, descriptors).Entries {
		if !phrase[entry.Key] {
			unitSet.Entries = append(unitSet.Entries, entry)
		}
	}
	return MergeSets(descriptors, ParseWithDescriptors(utterance, descriptors), unitSet).String()
}

func Merge(base, override string) string {
	base = strings.TrimSpace(base)
	override = strings.TrimSpace(override)
	if override == "" {
		return base
	}
	if base == "" {
		return override
	}
	return MergeWithDescriptors(nil, base, override)
}

func collectDescriptorKeys(descriptors []Descriptor) []string {
	if len(descriptors) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(descriptors)*2)
	keys := make([]string, 0, len(descriptors)*2)
	add := func(k string) {
		if k == "" {
			return
		}
		if _, ok := seen[k]; ok {
			return
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}
	for _, d := range descriptors {
		for _, key := range d.Keys() {
			add(key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	return keys
}

func matchKeyWithDescriptors(s string, pos int, descKeys []string) (string, int) {
	rem := s[pos:]
	for _, key := range descKeys {
		if strings.HasPrefix(rem, key) {
			return key, pos + len(key)
		}
	}
	for _, prefix := range defaultMultiCharKeys {
		if strings.HasPrefix(rem, prefix) {
			return prefix, pos + len(prefix)
		}
	}
	return s[pos : pos+1], pos + 1
}

func isDigit(b byte) bool {
	return b >= '0' && b <= '9'
}
