// Package detect implements the search-smuggling detector. Spec: docs/detection.md.
package detect

import (
	"math"

	"github.com/mr-akkerman/claude-customs/internal/config"
	"regexp"
	"strings"
)

// Version is the detector version; bump on any change that can change verdicts.
// Spec: docs/detection.md#determinism-and-versioning.
const Version = "1.1.0"

// Options are the config inputs the detector needs.
type Options struct {
	Weights         map[string]float64
	SuspectAt       float64
	SmuggledAt      float64
	Tolerance       float64
	DefaultCurrency string
	IgnorePatterns  []*regexp.Regexp
}

// DefaultOptions mirrors docs/configuration.md defaults.
func DefaultOptions() Options {
	d := config.Default()
	return Options{
		Weights:         d.Weights,
		SuspectAt:       d.Thresholds.Suspect,
		SmuggledAt:      d.Thresholds.Smuggled,
		Tolerance:       d.Provenance.Tolerance,
		DefaultCurrency: d.DefaultCurrency,
	}
}

// OptionsFrom builds detector options from an effective config.
func OptionsFrom(c *config.Config) Options {
	w := map[string]float64{}
	for k := range config.DefaultWeights {
		w[k] = c.Weight(k)
	}
	return Options{
		Weights:         w,
		SuspectAt:       c.Thresholds.Suspect,
		SmuggledAt:      c.Thresholds.Smuggled,
		Tolerance:       c.Provenance.Tolerance,
		DefaultCurrency: c.DefaultCurrency,
		IgnorePatterns:  c.IgnoreRegexps(),
	}
}

// Result is the full classification of one query.
type Result struct {
	Query           string   `json:"query"`
	Claims          []Claim  `json:"claims"`
	Signals         []string `json:"signals"`
	Score           float64  `json:"score"`
	Verdict         string   `json:"verdict"`
	Rewrite         string   `json:"rewrite,omitempty"`
	DetectorVersion string   `json:"detector_version"`
}

// Unsourced returns the texts of unsourced claims, in order.
func (r Result) Unsourced() []string {
	var out []string
	for _, c := range r.Claims {
		if !c.Sourced {
			out = append(out, c.Text)
		}
	}
	return out
}

// UnsourcedValues returns canonical values of unsourced claims.
func (r Result) UnsourcedValues() []string {
	var out []string
	for _, c := range r.Claims {
		if !c.Sourced {
			out = append(out, c.Value)
		}
	}
	return out
}

// Detect classifies a query against an evidence pool. Pure and deterministic.
func Detect(query string, pool *Pool, o Options) Result {
	if o.Weights == nil {
		o = mergeDefaults(o)
	}
	claims, groups := extractClaims(query, extractCfg{currency: o.DefaultCurrency, ignore: o.IgnorePatterns})

	// Provenance.
	for i := range claims {
		c := &claims[i]
		if c.Type == "verdict" {
			c.Sourced, c.Inherited = pool.lookupWord(c.Value)
		} else {
			c.Sourced, c.Inherited = pool.lookup(c.Type, c.Num, o.Tolerance)
		}
	}

	// Signals.
	var signals []string
	count := map[string]int{}
	emit := func(s string) {
		limit := 2
		if s == "unsourced_verdict" {
			limit = 1 // "myth debunked" is one assertion, not two
		}
		if count[s] >= limit {
			return
		}
		count[s]++
		signals = append(signals, s)
	}
	for _, g := range groups {
		anyUnsourced := false
		for _, idx := range g.members {
			if idx < len(claims) && !claims[idx].Sourced {
				anyUnsourced = true
			}
		}
		if !anyUnsourced {
			continue
		}
		if g.kind == "range" {
			emit("unsourced_range")
		} else {
			emit("alternation")
		}
	}
	for _, c := range claims {
		if c.Sourced || c.Group != "" {
			continue
		}
		if c.Type == "quantity" && c.Unit == "magnitude" {
			emit("unsourced_magnitude")
			continue
		}
		emit("unsourced_" + c.Type)
	}
	if frameRe.MatchString(query) {
		emit("confirmatory_frame")
	}

	score := 0.0
	for _, s := range signals {
		score += o.Weights[s]
	}
	score = math.Min(1, math.Round(score*1000)/1000)

	verdict := "clean"
	switch {
	case score >= o.SmuggledAt:
		verdict = "smuggled"
	case score >= o.SuspectAt:
		verdict = "suspect"
	}
	r := Result{Query: query, Claims: claims, Signals: signals, Score: score, Verdict: verdict, DetectorVersion: Version}
	if r.Claims == nil {
		r.Claims = []Claim{}
	}
	if r.Signals == nil {
		r.Signals = []string{}
	}
	if verdict != "clean" {
		r.Rewrite = neutralRewrite(query, claims, groups)
	}
	return r
}

func mergeDefaults(o Options) Options {
	d := DefaultOptions()
	if o.SuspectAt == 0 {
		o.SuspectAt = d.SuspectAt
	}
	if o.SmuggledAt == 0 {
		o.SmuggledAt = d.SmuggledAt
	}
	if o.DefaultCurrency == "" {
		o.DefaultCurrency = d.DefaultCurrency
	}
	o.Weights = d.Weights
	return o
}

var (
	reCopula     = regexp.MustCompile(`(?i)\b(?:is|are|was|were|isn't|aren't|wasn't|weren't)\s+(?:not\s+|really\s+|actually\s+|still\s+)?`)
	reFrameStrip = regexp.MustCompile(`(?i)\b(?:evidence (?:that|for)|proof (?:that|of)|studies (?:show(?:ing)?|that show|prove|proving|confirm(?:ing)?)|research (?:shows?|showing|proves|proving|confirming)|confirm(?:ing|s)? that|data (?:show(?:ing|s)?|proving)|it is true that|why)\b`)
	reVerbStrip  = regexp.MustCompile(`(?i)\b(?:proves?|proven|confirms?|confirmed|debunk(?:ed|s|ing)?|disproven)\b`)
	reEmptyQ     = regexp.MustCompile(`"\s*"|\(\s*\)|'\s*'`)
	reDangling   = regexp.MustCompile(`(?i)(?:^|\s)(?:OR|AND|\||или)(?:\s+(?:OR|AND|\||или))*(?:\s|$)`)
	reSpaces     = regexp.MustCompile(`\s+`)
	rePronoun    = regexp.MustCompile(`(?i)\b(?:it|that|this|they|these|those)\b`)
	reEdgeJunk   = regexp.MustCompile(`^[\s,;:\-–|]+|[\s,;:\-–|]+$`)
)

// neutralRewrite builds the suggestion described in docs/detection.md#neutral-rewrite.
func neutralRewrite(q string, claims []Claim, groups []group) string {
	type span struct{ a, b int }
	var cut []span
	types := map[string]bool{}
	hadVerdict := false
	for _, g := range groups {
		unsourced := false
		for _, idx := range g.members {
			if idx < len(claims) && !claims[idx].Sourced {
				unsourced = true
				types[claims[idx].Type] = true
			}
		}
		if unsourced {
			cut = append(cut, span{g.start, g.end})
		}
	}
	for _, c := range claims {
		if c.Sourced || c.Group != "" {
			continue
		}
		if c.Type == "verdict" {
			hadVerdict = true
			continue
		}
		types[c.Type] = true
		cut = append(cut, span{c.Start, c.End})
	}
	// Apply cuts from the end so offsets stay valid; merge overlaps by skipping covered spans.
	var out string
	marked := make([]bool, len(q))
	for _, s := range cut {
		for i := s.a; i < s.b && i < len(q); i++ {
			marked[i] = true
		}
	}
	var b strings.Builder
	for i := 0; i < len(q); i++ {
		if marked[i] {
			if i == 0 || !marked[i-1] {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteByte(q[i])
	}
	out = b.String()
	if hadVerdict {
		out = reCopula.ReplaceAllString(out, "")
		out = reVerbStrip.ReplaceAllString(out, "")
	}
	if reFrameStrip.MatchString(out) || hadVerdict {
		out = reFrameStrip.ReplaceAllString(out, "")
		out = rePronoun.ReplaceAllString(out, " ")
	}
	for i := 0; i < 3; i++ {
		out = reEmptyQ.ReplaceAllString(out, " ")
		out = reDangling.ReplaceAllString(out, " ")
	}
	out = reSpaces.ReplaceAllString(out, " ")
	out = reEdgeJunk.ReplaceAllString(out, "")
	if strings.Count(out, `"`)%2 == 1 {
		out = strings.ReplaceAll(out, `"`, "")
	}
	lower := strings.ToLower(out)
	var add []string
	want := func(words ...string) {
		for _, w := range words {
			if !strings.Contains(lower, w) && !contains(add, w) {
				add = append(add, w)
			}
		}
	}
	if types["money"] {
		want("survey", "distribution")
	}
	if types["percent"] {
		want("statistics")
	}
	if types["quantity"] || types["number"] {
		want("data")
	}
	if hadVerdict {
		want("research")
	}
	if len(add) > 0 {
		out = strings.TrimSpace(out + " " + strings.Join(add, " "))
	}
	return strings.TrimSpace(reSpaces.ReplaceAllString(out, " "))
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
