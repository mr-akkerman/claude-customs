package detect

import (
	"math"
	"sort"
	"strings"
)

// Pool is the evidence pool: what the agent was entitled to know. Spec: docs/detection.md#evidence-pool.
// Exported fields are persisted between hook invocations.
type Pool struct {
	Nums           []float64       `json:"nums"`
	InheritedNums  []float64       `json:"inherited_nums"`
	Words          map[string]bool `json:"words"`
	InheritedWords map[string]bool `json:"inherited_words"`
	sorted         bool
}

// MaxPoolValues caps memory for extreme transcripts.
const MaxPoolValues = 500_000

func NewPool() *Pool {
	return &Pool{Words: map[string]bool{}, InheritedWords: map[string]bool{}}
}

// Add ingests evidence text. inherited marks text that came only from a parent's task prompt.
func (p *Pool) Add(text string, inherited bool) {
	if text == "" {
		return
	}
	if p.Words == nil {
		p.Words = map[string]bool{}
	}
	if p.InheritedWords == nil {
		p.InheritedWords = map[string]bool{}
	}
	nums := ExtractNumbers(text)
	if inherited {
		if len(p.InheritedNums) < MaxPoolValues {
			p.InheritedNums = append(p.InheritedNums, nums...)
		}
	} else if len(p.Nums) < MaxPoolValues {
		p.Nums = append(p.Nums, nums...)
	}
	for _, m := range evalVocab.FindAllString(text, -1) {
		k := verdictKey(m)
		if inherited {
			p.InheritedWords[k] = true
		} else {
			p.Words[k] = true
		}
	}
	p.sorted = false
}

// Compact sorts and deduplicates numbers; call before lookups and before persisting.
func (p *Pool) Compact() {
	p.Nums = uniqSorted(p.Nums)
	p.InheritedNums = uniqSorted(p.InheritedNums)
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

// lookupNum returns (sourced, inheritedOnly).
func (p *Pool) lookupNum(v, tol float64) (bool, bool) {
	if p == nil {
		return false, false
	}
	if !p.sorted {
		p.Compact()
	}
	if near(p.Nums, v, tol) {
		return true, false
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
	if p.Words[key] {
		return true, false
	}
	if p.InheritedWords[key] {
		return true, true
	}
	return false, false
}
