package detect

import (
	"math"
	"regexp"
	"sort"
	"strings"
)

// Pool is the evidence pool: what the agent was entitled to know. Spec: docs/detection.md#evidence-pool.
//
// Evidence has two strengths. What the user wrote (and, for a subagent, its task prompt) is
// trusted with any type: if the user said "250 an hour", "$250" is theirs. What tools returned is
// trusted only for a matching type: a source sources "$250" only if it shows 250 as money, or if
// the number is not round (447, 274.5). Round numbers are what guesses look like, and every web
// page is full of incidental ones ("250 sunny days").
//
// Exported fields are persisted between hook invocations.
type Pool struct {
	Nums           []float64       `json:"user_nums"`
	InheritedNums  []float64       `json:"inherited_nums"`
	SrcNums        []float64       `json:"src_nums"`
	SrcMoney       []float64       `json:"src_money"`
	SrcPercent     []float64       `json:"src_percent"`
	Words          map[string]bool `json:"user_words"`
	InheritedWords map[string]bool `json:"inherited_words"`
	SrcWords       map[string]bool `json:"src_words"`
	sorted         bool
}

// Exclusion lists values that must not be learned from one piece of tool output: values the
// agent itself put into that tool call, or guesses a flagged search was looking for.
type Exclusion struct {
	Nums  []float64 `json:"nums,omitempty"`
	Words []string  `json:"words,omitempty"`
}

// Empty reports whether the exclusion removes nothing.
func (x *Exclusion) Empty() bool { return x == nil || (len(x.Nums) == 0 && len(x.Words) == 0) }

// Merge returns the union of two exclusions.
func (x *Exclusion) Merge(o *Exclusion) *Exclusion {
	if x.Empty() {
		return o
	}
	if o.Empty() {
		return x
	}
	return &Exclusion{Nums: append(append([]float64(nil), x.Nums...), o.Nums...), Words: append(append([]string(nil), x.Words...), o.Words...)}
}

// ExclusionFor returns the values of a text that the agent wrote itself (tool input).
func ExclusionFor(text string) *Exclusion {
	x := &Exclusion{Nums: ExtractNumbers(text)}
	for _, m := range evalVocab.FindAllString(text, -1) {
		x.Words = append(x.Words, verdictKey(m))
	}
	if x.Empty() {
		return nil
	}
	return x
}

// TaintOf returns the guesses of a flagged result: its unsourced claim values.
func TaintOf(r Result) *Exclusion {
	x := &Exclusion{}
	for _, c := range r.Claims {
		if c.Sourced {
			continue
		}
		if c.Type == "verdict" {
			x.Words = append(x.Words, strings.TrimPrefix(c.Value, "verdict:"))
		} else {
			x.Nums = append(x.Nums, c.Num)
		}
	}
	if x.Empty() {
		return nil
	}
	return x
}

// MaxPoolValues caps memory for extreme transcripts.
const MaxPoolValues = 500_000

// excludeTol is the tolerance for exclusions: a guess of 250 also blocks 250.00.
const excludeTol = 0.005

func NewPool() *Pool {
	return &Pool{Words: map[string]bool{}, InheritedWords: map[string]bool{}, SrcWords: map[string]bool{}}
}

func (p *Pool) init() {
	if p.Words == nil {
		p.Words = map[string]bool{}
	}
	if p.InheritedWords == nil {
		p.InheritedWords = map[string]bool{}
	}
	if p.SrcWords == nil {
		p.SrcWords = map[string]bool{}
	}
}

func appendCapped(dst, v []float64) []float64 {
	if len(dst) >= MaxPoolValues {
		return dst
	}
	return append(dst, v...)
}

// Add ingests what the user wrote. inherited marks text that came only from a parent's task
// prompt (a subagent's first message).
func (p *Pool) Add(text string, inherited bool) {
	if text == "" {
		return
	}
	p.init()
	nums := ExtractNumbers(text)
	if inherited {
		p.InheritedNums = appendCapped(p.InheritedNums, nums)
	} else {
		p.Nums = appendCapped(p.Nums, nums)
	}
	for _, m := range evalVocab.FindAllString(text, -1) {
		if inherited {
			p.InheritedWords[verdictKey(m)] = true
		} else {
			p.Words[verdictKey(m)] = true
		}
	}
	p.sorted = false
}

// AddSource ingests tool output, minus the values in ex.
func (p *Pool) AddSource(text string, ex *Exclusion) {
	if text == "" {
		return
	}
	p.init()
	keep := func(v []float64) []float64 {
		if ex.Empty() || len(ex.Nums) == 0 {
			return v
		}
		out := v[:0:0]
		for _, x := range v {
			if !nearAny(ex.Nums, x, excludeTol) {
				out = append(out, x)
			}
		}
		return out
	}
	p.SrcNums = appendCapped(p.SrcNums, keep(ExtractNumbers(text)))
	money, pct := extractTyped(text)
	p.SrcMoney = appendCapped(p.SrcMoney, keep(money))
	p.SrcPercent = appendCapped(p.SrcPercent, keep(pct))
	// A source only supports a verdict it actually states ("X is safe", "proven"), not every
	// occurrence of the word ("store in a safe place").
	banned := map[string]bool{}
	if ex != nil {
		for _, w := range ex.Words {
			banned[w] = true
		}
	}
	for _, re := range []*regexp.Regexp{verdictCopula, verdictComp, verdictVerb, verdictRu} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			key := m[0]
			if len(m) > 1 && m[1] != "" {
				key = m[1]
			}
			if k := verdictKey(key); !banned[k] {
				p.SrcWords[k] = true
			}
		}
	}
	p.sorted = false
}

// Typed evidence grammar: currency before or after the number, ranges carrying the unit to the
// bare endpoint ("$200-300", "8–15%").
var (
	curPre     = `(?:[$€£¥₽]|\b(?:USD|EUR|GBP|RUB|US\$|C\$|A\$)\s?)`
	curPost    = `(?:\s?(?:[$€£¥₽]|(?:USD|EUR|GBP|RUB|dollars?|euros?|pounds?|bucks)\b|руб|долл|евро))`
	evRangeSep = `\s?(?:-|–|—|to|до)\s?`
	numSuf     = `(` + numPat + `)(` + sufPat + `)`
	moneyPreR  = regexp.MustCompile(curPre + numSuf + `(?:` + evRangeSep + `(?:` + curPre + `)?` + numSuf + `)?`)
	moneyPost  = regexp.MustCompile(numSuf + `(?:` + evRangeSep + numSuf + `)?` + curPost)
	// Prices written without a currency sign: "charge 120 per session", "rate of 95 an hour".
	moneyRate = regexp.MustCompile(`(?i)` + numSuf + `\s?(?:per|an?|/)\s?(?:hour|hr|session|visit|month|mo|year|yr|day|week|час|сеанс|месяц|год)\b`)
	moneyVerb = regexp.MustCompile(`(?i)\b(?:charges?|charged|costs?|priced?|prices|fees?|rates?|paid|pays?|earns?|salary|стоит|стоимость|цена)\s+(?:of\s+|is\s+|at\s+|around\s+|about\s+|from\s+|~|—\s|-\s|:\s)?` + numSuf)
	pctR      = regexp.MustCompile(`(` + numPat + `)(?:` + evRangeSep + `(` + numPat + `))?\s?(?:%|percent\b|pct\b|процент[а-я]*|por ciento|Prozent)`)
)

func extractTyped(text string) (money, pct []float64) {
	text = spaceThousandsRe.ReplaceAllStringFunc(text, func(m string) string {
		return strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, m)
	})
	add := func(dst []float64, lit, suf string) []float64 {
		if lit == "" {
			return dst
		}
		if v, ok := parseNumber(lit, suf); ok {
			dst = append(dst, v)
		}
		return dst
	}
	for _, re := range []*regexp.Regexp{moneyPreR, moneyPost, moneyRate, moneyVerb} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			money = add(money, m[1], m[2])
			if len(m) > 4 {
				money = add(money, m[3], m[4])
			}
		}
	}
	for _, m := range pctR.FindAllStringSubmatch(text, -1) {
		pct = add(pct, m[1], "")
		pct = add(pct, m[2], "")
	}
	return money, pct
}

// Compact sorts and deduplicates numbers; call before lookups and before persisting.
func (p *Pool) Compact() {
	p.Nums = uniqSorted(p.Nums)
	p.InheritedNums = uniqSorted(p.InheritedNums)
	p.SrcNums = uniqSorted(p.SrcNums)
	p.SrcMoney = uniqSorted(p.SrcMoney)
	p.SrcPercent = uniqSorted(p.SrcPercent)
	p.sorted = true
}

func uniqSorted(v []float64) []float64 {
	if len(v) == 0 {
		return v
	}
	sort.Float64s(v)
	out := v[:1]
	for _, x := range v[1:] {
		if x != out[len(out)-1] {
			out = append(out, x)
		}
	}
	return out
}

func near(sorted []float64, v, tol float64) bool {
	if len(sorted) == 0 {
		return false
	}
	lo := v - math.Abs(v)*tol
	hi := v + math.Abs(v)*tol
	i := sort.SearchFloat64s(sorted, lo)
	return i < len(sorted) && sorted[i] <= hi
}

func nearAny(vals []float64, v, tol float64) bool {
	for _, x := range vals {
		if math.Abs(x-v) <= math.Abs(v)*tol {
			return true
		}
	}
	return false
}

// round reports whether a value looks like a guess: a whole multiple of 10 (250, 300, 15000,
// 11M). Specific values (447, 274.5, 95) are hard to hit by accident.
func round(v float64) bool {
	return v == math.Trunc(v) && math.Mod(math.Abs(v), 10) == 0
}

// lookup returns (sourced, inheritedOnly) for a numeric claim of the given type.
func (p *Pool) lookup(typ string, v, tol float64) (bool, bool) {
	if p == nil {
		return false, false
	}
	if !p.sorted {
		p.Compact()
	}
	if near(p.Nums, v, tol) {
		return true, false
	}
	switch typ {
	case "money":
		if near(p.SrcMoney, v, tol) || (!round(v) && near(p.SrcNums, v, tol)) {
			return true, false
		}
	case "percent":
		if near(p.SrcPercent, v, tol) || (!round(v) && near(p.SrcNums, v, tol)) {
			return true, false
		}
	default:
		if near(p.SrcNums, v, tol) {
			return true, false
		}
	}
	if near(p.InheritedNums, v, tol) {
		return true, true
	}
	return false, false
}

func (p *Pool) lookupWord(key string) (bool, bool) {
	if p == nil {
		return false, false
	}
	key = strings.TrimPrefix(key, "verdict:")
	if p.Words[key] || p.SrcWords[key] {
		return true, false
	}
	if p.InheritedWords[key] {
		return true, true
	}
	return false, false
}
