package detect

import (
	"regexp"
	"strconv"
	"strings"
)

// Number and suffix grammar shared by query claims and evidence extraction.
// Spec: docs/detection.md#normalization.
const (
	numPat = `\d{1,3}(?:,\d{3})+(?:\.\d+)?|\d+(?:[.,]\d+)?`
	sufPat = `(?:\s?(?:(?:k|K|mm|MM|m|M|bn|BN|b|B|thousand|million|billion|trillion)\b|тыс\.?|млн|млрд))?`
)

var numberRe = regexp.MustCompile(`(` + numPat + `)` + `(` + sufPat + `)`)

// parseNumber converts the number literal and suffix into a float.
func parseNumber(lit, suf string) (float64, bool) {
	lit = strings.TrimSpace(lit)
	// Thousands vs decimal comma: "1,500" -> 1500, "1,5" -> 1.5, "1,234,567.8" -> 1234567.8
	if strings.Count(lit, ",") >= 1 && strings.Contains(lit, ".") {
		lit = strings.ReplaceAll(lit, ",", "")
	} else if i := strings.IndexByte(lit, ','); i >= 0 {
		parts := strings.Split(lit, ",")
		thousands := len(parts) > 1
		for _, p := range parts[1:] {
			if len(p) != 3 {
				thousands = false
			}
		}
		if thousands {
			lit = strings.ReplaceAll(lit, ",", "")
		} else if len(parts) == 2 {
			lit = parts[0] + "." + parts[1]
		} else {
			return 0, false
		}
	}
	v, err := strconv.ParseFloat(lit, 64)
	if err != nil {
		return 0, false
	}
	return v * suffixMult(suf), true
}

func suffixMult(suf string) float64 {
	s := strings.ToLower(strings.TrimSpace(suf))
	s = strings.TrimSuffix(s, ".")
	switch s {
	case "k", "thousand", "тыс":
		return 1e3
	case "m", "mm", "million", "млн":
		return 1e6
	case "b", "bn", "billion", "млрд":
		return 1e9
	case "trillion":
		return 1e12
	}
	return 1
}

// formatNum renders a canonical number without trailing zeros.
func formatNum(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// spaceThousandsRe matches "5 000" / "1 200 000" (regular, no-break or thin space), common in
// Russian and French sources. Only used for evidence, never for query claims.
var spaceThousandsRe = regexp.MustCompile(`\b\d{1,3}(?:[\x{00A0}\x{202F} ]\d{3})+\b`)

// ExtractNumbers returns every numeric value in free text, both raw and
// suffix-expanded, for building the evidence pool.
func ExtractNumbers(text string) []float64 {
	var out []float64
	for _, m := range numberRe.FindAllStringSubmatch(text, -1) {
		raw, ok := parseNumber(m[1], "")
		if !ok {
			continue
		}
		out = append(out, raw)
		if m[2] != "" {
			if v, ok := parseNumber(m[1], m[2]); ok && v != raw {
				out = append(out, v)
			}
		}
	}
	for _, m := range spaceThousandsRe.FindAllString(text, -1) {
		lit := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, m)
		if v, ok := parseNumber(lit, ""); ok {
			out = append(out, v)
		}
	}
	return out
}
