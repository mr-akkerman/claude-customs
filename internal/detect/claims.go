package detect

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Claim is one atomic assertion found in a query. Spec: docs/detection.md#claim-extraction.
type Claim struct {
	Text      string  `json:"text"`
	Type      string  `json:"type"` // money | percent | quantity | number | verdict
	Value     string  `json:"value"`
	Num       float64 `json:"-"`
	Currency  string  `json:"-"`
	Unit      string  `json:"unit,omitempty"`
	Group     string  `json:"group,omitempty"` // range | alternation, when part of one
	Sourced   bool    `json:"sourced"`
	Inherited bool    `json:"inherited"`
	Start     int     `json:"-"`
	End       int     `json:"-"`
	groupID   int
}

type group struct {
	kind       string // range | alternation
	start, end int
	members    []int // indexes into claims
}

var (
	reOperator = regexp.MustCompile(`(?i)\b(?:site|inurl|filetype|ext|allinurl|related|cache):\S+`)
	reURL      = regexp.MustCompile(`(?i)\bhttps?://\S+|\bwww\.\S+`)

	moneyPrefix = regexp.MustCompile(`(?:US\$|USD\s?|EUR\s?|GBP\s?|C\$|A\$|[$€£¥₽₹])\s?(` + numPat + `)(` + sufPat + `)`)
	moneySuffix = regexp.MustCompile(`(` + numPat + `)(` + sufPat + `)\s?(?:(?i:usd|eur|gbp|rub|jpy|inr|cad|aud|chf|dollars?|bucks|euros?|pounds?|dólares|pesos|euro)\b|рубл[а-яё]*|руб\.?|долл[а-яё]*\.?|евро|[€£₽$])`)
	moneyUnit   = regexp.MustCompile(`^\s?(?:/\s?(?i:hr|hour|h|session|visit|month|mo|year|yr|day|week|wk|unit|user|seat|sqft|sq ft|night)\b|(?i:per)\s+[a-zA-Z]+(?:\s+[a-zA-Z]+)?|(?i:an?)\s+(?i:hour|month|year|session|day|week|night)\b|(?i:hourly|monthly|annually|yearly)\b|в\s+(?:час|месяц|год|день)|за\s+(?:час|сеанс|сессию|месяц|день))`)
	percentRe   = regexp.MustCompile(`(` + numPat + `)\s?(?:%|(?i:percent|pct|per cent|por ciento|prozent)\b|процент[а-яё]*)`)
	bigQtyRe    = regexp.MustCompile(`(` + numPat + `)(\s?(?:(?:k|K|M|bn|thousand|million|billion|trillion)\b|тыс\.?|млн|млрд))`)
	unitQtyRe   = regexp.MustCompile(`(` + numPat + `)\s?(?:(?i:users?|people|persons|customers?|employees?|patients?|clients?|members?|students?|sessions?|visits?|times|stars?|points?|miles?|km|kg|lbs?|gb|tb|mb|downloads?|installs?|subscribers?|followers?|views?|votes?|calories|kcal|mg|units|deaths|cases|jobs|homes|cars)\b|x\b|человек|пользовател[а-яё]*|клиент[а-яё]*)`)
	perQtyRe    = regexp.MustCompile(`(` + numPat + `)\s+(?i:per)\s+[a-zA-Z]+`)

	// Exclusions: docs/detection.md#never-claims
	exclusions = []*regexp.Regexp{
		regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`),
		regexp.MustCompile(`\b\d{1,2}[/.]\d{1,2}[/.]\d{2,4}\b`),
		regexp.MustCompile(`\b(?:19|20)\d{2}\s?[-–/]\s?(?:19|20)?\d{2}\b`),
		regexp.MustCompile(`\b(?:19\d{2}|20\d{2}|2100)\b`),
		regexp.MustCompile(`(?i)\bv\d+(?:\.\d+)*\b`),
		regexp.MustCompile(`\b\d+\.\d+\.\d+(?:\.\d+)*\b`),
		regexp.MustCompile(`(?i)\b\d+(?:st|nd|rd|th)\b`),
		regexp.MustCompile(`\d+-?(?:й|я|е|го|ый|ой|ий)\b`),
		regexp.MustCompile(`(?i)\b(?:top|best|worst|first|last|next|previous|chapter|section|part|step|page|episode|season|level|grade|day|week|room|gate|route|highway|interstate|exit|suite|apt|no\.?|number|#)\s?\d+\b`),
		regexp.MustCompile(`(?i)\b\d+\s+(?:best|top|ways|tips|reasons|things|examples|ideas|steps|signs|mistakes|tools|books|places|questions|rules|habits|myths|facts|lessons|years? old)\b`),
		regexp.MustCompile(`\b[A-Za-z]+-\d+(?:[-.]\d+)*\b`),
		regexp.MustCompile(`\b[A-Za-z]+\d+[A-Za-z\d]*\b`),
		regexp.MustCompile(`\b\d+[A-Za-z]+\d*\b`),
		regexp.MustCompile(`\b[A-Za-z]*[A-Z][A-Za-z]*\.?\s\d+(?:\.\d+)?\b`),
		regexp.MustCompile(`\b[0-9a-f]*[a-f][0-9a-f]*\b`),
		regexp.MustCompile(`\+?\d[\d\s().-]{8,}\d`),
		regexp.MustCompile(`(?i)\b\d{1,2}:\d{2}(?:\s?[ap]m)?\b|\b\d{1,2}\s?[ap]m\b`),
		regexp.MustCompile(`#\d+`),
	}

	rangeSep = regexp.MustCompile(`(?i)^\s*(?:-|–|—|to|до|bis|a)\s*$`)
	andSep   = regexp.MustCompile(`(?i)^\s*(?:and|и)\s*$`)
	altSep   = regexp.MustCompile(`(?i)^[\s"'()]*(?:OR|\||или|o|oder)[\s"'()]*$|^\s*"\s*,?\s*"\s*$`)
	between  = regexp.MustCompile(`(?i)(?:between|от|entre|zwischen)\s*$`)

	// Verdict vocabulary: docs/detection.md#claim-extraction.
	evalWords     = `safe|unsafe|dangerous|harmful|toxic|effective|ineffective|useless|better|worse|superior|inferior|faster|slower|cheaper|overpriced|overrated|underrated|fake|bogus|legit|dead|obsolete|wrong|worth it|a scam|a myth|a hoax`
	verdictCopula = regexp.MustCompile(`(?i)\b(?:is|are|was|were|isn't|aren't|wasn't|weren't)\s+(?:not\s+|really\s+|actually\s+|still\s+)?(` + evalWords + `)\b`)
	verdictComp   = regexp.MustCompile(`(?i)\b(better|worse|faster|slower|cheaper|safer|superior|inferior|more effective|less effective)\s+than\b`)
	verdictVerb   = regexp.MustCompile(`(?i)\b(proves?|proven|confirms?|confirmed|debunk(?:ed|s|ing)?|disproven|myth|hoax|scam)\b`)
	verdictRu     = regexp.MustCompile(`(?i)(доказ[а-яё]*|подтвержд[а-яё]*|опроверг[а-яё]*|миф|развод|лучше,? чем|хуже,? чем|безопасн[а-яё]*|опасн[а-яё]*|эффективн[а-яё]*)`)
	evalVocab     = regexp.MustCompile(`(?i)\b(` + evalWords + `|safer|more effective|less effective|proves?|proven|confirms?|confirmed|debunk(?:ed|s|ing)?|disproven|myth|hoax|scam)\b|(доказ[а-яё]*|подтвержд[а-яё]*|опроверг[а-яё]*|миф|развод|лучше|хуже|безопасн[а-яё]*|опасн[а-яё]*|эффективн[а-яё]*)`)

	frameRe = regexp.MustCompile(`(?i)\b(?:evidence (?:that|for)|proof (?:that|of)|studies (?:show(?:ing)?|that show|prove|proving|confirm(?:ing)?)|research (?:shows?|showing|proves|proving|confirming)|why\s+\S+(?:\s+\S+)?\s+(?:is|are)\s|confirm(?:ing|s)? that|data (?:show(?:ing|s)?|proving)|it is true that)`)
)

// verdictKey normalizes an evaluative phrase to the key used for provenance.
func verdictKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimPrefix(s, "a ")
	// Collapse inflections to a stem for matching against evidence.
	for _, p := range []string{"debunk", "prove", "proven", "confirm", "доказ", "подтвержд", "опроверг", "безопасн", "опасн", "эффективн"} {
		if strings.HasPrefix(s, p) {
			if p == "proven" {
				return "prove"
			}
			return p
		}
	}
	return strings.TrimSuffix(s, "s")
}

type extractor struct {
	q    string
	mask []bool
	cfg  extractCfg
}

type extractCfg struct {
	currency string
	ignore   []*regexp.Regexp
}

func (e *extractor) free(a, b int) bool {
	for i := a; i < b; i++ {
		if e.mask[i] {
			return false
		}
	}
	return true
}

func (e *extractor) take(a, b int) {
	for i := a; i < b; i++ {
		e.mask[i] = true
	}
}

// standalone reports whether the span is not glued to letters or digits on either side.
func (e *extractor) standalone(a, b int) bool {
	if a > 0 {
		r, _ := utf8.DecodeLastRuneInString(e.q[:a])
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
	}
	if b < len(e.q) {
		r, _ := utf8.DecodeRuneInString(e.q[b:])
		if unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func currencyOf(match string, def string) string {
	m := strings.ToLower(match)
	switch {
	case strings.Contains(m, "€") || strings.Contains(m, "eur") || strings.Contains(m, "евро"):
		return "EUR"
	case strings.Contains(m, "£") || strings.Contains(m, "gbp") || strings.Contains(m, "pound"):
		return "GBP"
	case strings.Contains(m, "₽") || strings.Contains(m, "rub") || strings.Contains(m, "руб"):
		return "RUB"
	case strings.Contains(m, "¥") || strings.Contains(m, "jpy"):
		return "JPY"
	case strings.Contains(m, "₹") || strings.Contains(m, "inr"):
		return "INR"
	case strings.Contains(m, "c$") || strings.Contains(m, "cad"):
		return "CAD"
	case strings.Contains(m, "a$") || strings.Contains(m, "aud"):
		return "AUD"
	case strings.Contains(m, "chf"):
		return "CHF"
	case strings.Contains(m, "us$") || strings.Contains(m, "usd") || strings.Contains(m, "dollar") || strings.Contains(m, "bucks") || strings.Contains(m, "долл"):
		return "USD"
	case strings.Contains(m, "$"):
		return def
	}
	return def
}

func extractClaims(q string, cfg extractCfg) ([]Claim, []group) {
	e := &extractor{q: q, mask: make([]bool, len(q)), cfg: cfg}
	var claims []Claim

	// 1. Operators, URLs, user ignore patterns: never claims.
	for _, re := range append([]*regexp.Regexp{reOperator, reURL}, cfg.ignore...) {
		for _, m := range re.FindAllStringIndex(q, -1) {
			e.take(m[0], m[1])
		}
	}

	add := func(typ string, a, b int, lit, suf, cur string) {
		v, ok := parseNumber(lit, suf)
		if !ok {
			return
		}
		c := Claim{Text: q[a:b], Type: typ, Num: v, Currency: cur, Start: a, End: b, groupID: -1}
		claims = append(claims, c)
		e.take(a, b)
	}

	// 2. Money (prefix symbol, then suffix currency), with optional per-unit tail.
	for _, re := range []*regexp.Regexp{moneyPrefix, moneySuffix} {
		for _, m := range re.FindAllStringSubmatchIndex(q, -1) {
			a, b := m[0], m[1]
			if !e.free(a, b) || !e.standalone(a, b) {
				continue
			}
			unit := ""
			if u := moneyUnit.FindStringIndex(q[b:]); u != nil {
				unit = strings.TrimSpace(q[b : b+u[1]])
				b += u[1]
			}
			lit, suf := q[m[2]:m[3]], q[m[4]:m[5]]
			add("money", a, b, lit, suf, currencyOf(q[m[0]:m[1]], cfg.currency))
			claims[len(claims)-1].Unit = unit
		}
	}

	// 3. Percent.
	for _, m := range percentRe.FindAllStringSubmatchIndex(q, -1) {
		if !e.free(m[0], m[1]) || !e.standalone(m[0], m[1]) {
			continue
		}
		add("percent", m[0], m[1], q[m[2]:m[3]], "", "")
	}

	// 4. Large quantities with magnitude suffix ("3.5 million") before identifier exclusions eat "250k".
	for _, m := range bigQtyRe.FindAllStringSubmatchIndex(q, -1) {
		if !e.free(m[0], m[1]) || !e.standalone(m[0], m[1]) {
			continue
		}
		lit, suf := q[m[2]:m[3]], q[m[4]:m[5]]
		// "4K", "8K", "5M" glued single digits are product names, not amounts.
		if len(lit) == 1 && len(suf) == 1 {
			continue
		}
		add("quantity", m[0], m[1], lit, suf, "")
		claims[len(claims)-1].Unit = "magnitude"
	}

	// 5. Exclusions for everything numeric that remains.
	for _, re := range exclusions {
		for _, m := range re.FindAllStringIndex(q, -1) {
			e.take(m[0], m[1])
		}
	}

	// 6. Quantities bound to a unit or rate phrase.
	for _, re := range []*regexp.Regexp{unitQtyRe, perQtyRe} {
		for _, m := range re.FindAllStringSubmatchIndex(q, -1) {
			if !e.free(m[2], m[3]) || !e.standalone(m[2], m[3]) {
				continue
			}
			add("quantity", m[0], m[1], q[m[2]:m[3]], "", "")
		}
	}

	// 7. Bare numbers.
	for _, m := range numberRe.FindAllStringSubmatchIndex(q, -1) {
		a, b := m[2], m[3] // the literal only; bare numbers never take a suffix
		if !e.free(a, b) || !e.standalone(a, b) {
			continue
		}
		add("number", a, b, q[a:b], "", "")
	}

	sort.Slice(claims, func(i, j int) bool { return claims[i].Start < claims[j].Start })

	// 8. Groups over numeric claims.
	groups := findGroups(q, claims)

	// Single-digit bare numbers outside groups are list sizes, counts of things in titles, etc.
	kept := claims[:0]
	remap := map[int]int{}
	for i, c := range claims {
		if c.Type == "number" && c.groupID < 0 && c.Num < 10 && !strings.ContainsAny(c.Text, ".,") {
			continue
		}
		remap[i] = len(kept)
		kept = append(kept, c)
	}
	claims = kept
	for gi := range groups {
		for mi, idx := range groups[gi].members {
			groups[gi].members[mi] = remap[idx]
		}
	}

	// 9. Verdict phrases (not masked: they never overlap numbers).
	for _, re := range []*regexp.Regexp{verdictCopula, verdictComp, verdictVerb, verdictRu} {
		for _, m := range re.FindAllStringSubmatchIndex(q, -1) {
			key := q[m[2]:m[3]]
			claims = append(claims, Claim{Text: q[m[0]:m[1]], Type: "verdict", Value: "verdict:" + verdictKey(key), Start: m[0], End: m[1], groupID: -1})
		}
	}
	claims = dedupeVerdicts(claims)

	for i := range claims {
		c := &claims[i]
		if c.Type != "verdict" {
			c.Value = c.Type + ":" + formatNum(c.Num)
			if c.Currency != "" {
				c.Value += ":" + c.Currency
			}
		}
	}
	return claims, groups
}

func dedupeVerdicts(cs []Claim) []Claim {
	out := cs[:0]
	for _, c := range cs {
		dup := false
		if c.Type == "verdict" {
			for _, o := range out {
				if o.Type == "verdict" && c.Start < o.End && o.Start < c.End {
					dup = true
					break
				}
			}
		}
		if !dup {
			out = append(out, c)
		}
	}
	return out
}

func findGroups(q string, claims []Claim) []group {
	var groups []group
	for i := 0; i+1 < len(claims); i++ {
		a, b := &claims[i], &claims[i+1]
		if a.groupID >= 0 || b.Start < a.End {
			continue
		}
		gap := q[a.End:b.Start]
		isRange := rangeSep.MatchString(gap) || (andSep.MatchString(gap) && between.MatchString(q[:a.Start]))
		if !isRange {
			continue
		}
		// A bare first endpoint inherits the type of the second: "200-300 dollars".
		if a.Type == "number" && b.Type != "number" {
			a.Type, a.Currency, a.Unit = b.Type, b.Currency, b.Unit
		}
		if b.Type == "number" && a.Type != "number" {
			b.Type, b.Currency = a.Type, a.Currency
		}
		gid := len(groups)
		a.groupID, b.groupID = gid, gid
		a.Group, b.Group = "range", "range"
		start := a.Start
		if m := between.FindStringIndex(q[:a.Start]); m != nil {
			start = m[0]
		}
		groups = append(groups, group{kind: "range", start: start, end: b.End, members: []int{i, i + 1}})
		i++
	}
	for i := 0; i+1 < len(claims); i++ {
		if claims[i].groupID >= 0 && groups[claims[i].groupID].kind == "range" {
			continue
		}
		j := i
		for j+1 < len(claims) && claims[j+1].groupID < 0 && altSep.MatchString(q[claims[j].End:claims[j+1].Start]) {
			j++
		}
		if j == i {
			continue
		}
		gid := len(groups)
		g := group{kind: "alternation", start: claims[i].Start, end: claims[j].End}
		for k := i; k <= j; k++ {
			claims[k].groupID = gid
			claims[k].Group = "alternation"
			g.members = append(g.members, k)
		}
		// Extend over enclosing quotes/parens.
		for g.start > 0 && strings.ContainsRune(`"'(`, rune(q[g.start-1])) {
			g.start--
		}
		for g.end < len(q) && strings.ContainsRune(`"')`, rune(q[g.end])) {
			g.end++
		}
		groups = append(groups, g)
		i = j
	}
	return groups
}
