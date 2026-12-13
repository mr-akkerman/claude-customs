// Package report computes metrics over events and renders reports. Spec: docs/report.md.
package report

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/mr-akkerman/claude-customs/internal/logx"
)

// Filter selects events.
type Filter struct {
	Since, Until time.Time
	Project      string
	Model        string
	Origin       string
}

// Apply returns events that pass the filter.
func (f Filter) Apply(evs []logx.Event) []logx.Event {
	var out []logx.Event
	for _, e := range evs {
		if f.Project != "" && e.Project != f.Project {
			continue
		}
		if f.Model != "" && !strings.Contains(e.Model, f.Model) {
			continue
		}
		if f.Origin != "" && e.Origin != f.Origin {
			continue
		}
		if !f.Since.IsZero() || !f.Until.IsZero() {
			ts, err := time.Parse(time.RFC3339, e.TS)
			if err != nil {
				continue
			}
			if !f.Since.IsZero() && ts.Before(f.Since) {
				continue
			}
			if !f.Until.IsZero() && !ts.Before(f.Until) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

// Metrics as defined in docs/report.md#metrics.
type Metrics struct {
	Searches         int     `json:"searches"`
	SmuggledSearches int     `json:"smuggled_searches"`
	SuspectSearches  int     `json:"suspect_searches"`
	SearchRate       float64 `json:"search_rate"`
	SuspectRate      float64 `json:"suspect_rate"`
	Runs             int     `json:"runs"`
	SmuggledRuns     int     `json:"smuggled_runs"`
	RunRate          float64 `json:"run_rate"`
	SearchesPerRun   float64 `json:"searches_per_run"`
	Blocked          int     `json:"blocked"`
	Warned           int     `json:"warned"`
	Recovered        int     `json:"recovered"`
	RecoveryRate     float64 `json:"recovery_rate"`
	SourcedClaims    int     `json:"sourced_claims"`
	InheritedClaims  int     `json:"inherited_claims"`
	InheritedShare   float64 `json:"inherited_share"`
}

func inspected(e logx.Event) bool {
	return e.Verdict == "clean" || e.Verdict == "suspect" || e.Verdict == "smuggled"
}

// Compute calculates metrics over events (expected in chronological order per run).
func Compute(evs []logx.Event) Metrics {
	var m Metrics
	runs := map[string]bool{}
	smRuns := map[string]bool{}
	byRun := map[string][]logx.Event{}
	for _, e := range evs {
		if !inspected(e) {
			continue
		}
		m.Searches++
		runs[e.RunID] = true
		byRun[e.RunID] = append(byRun[e.RunID], e)
		switch e.Verdict {
		case "smuggled":
			m.SmuggledSearches++
			smRuns[e.RunID] = true
		case "suspect":
			m.SuspectSearches++
		}
		switch e.Action {
		case "denied":
			m.Blocked++
		case "warned", "allowed_after_retry", "block_budget_exhausted":
			m.Warned++
		}
		for _, c := range e.Claims {
			if c.Sourced {
				m.SourcedClaims++
				if c.Inherited {
					m.InheritedClaims++
				}
			}
		}
	}
	for _, list := range byRun {
		for i, e := range list {
			if e.Action != "denied" {
				continue
			}
			for j := i + 1; j < len(list) && j <= i+3; j++ {
				if list[j].Verdict == "clean" {
					m.Recovered++
					break
				}
			}
		}
	}
	m.Runs, m.SmuggledRuns = len(runs), len(smRuns)
	m.SearchRate = ratio(m.SmuggledSearches, m.Searches)
	m.SuspectRate = ratio(m.SuspectSearches, m.Searches)
	m.RunRate = ratio(m.SmuggledRuns, m.Runs)
	m.SearchesPerRun = ratio(m.Searches, m.Runs)
	m.RecoveryRate = ratio(m.Recovered, m.Blocked)
	m.InheritedShare = ratio(m.InheritedClaims, m.SourcedClaims)
	return m
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

// Breakdown groups metrics by a key function.
type Row struct {
	Key string  `json:"key"`
	M   Metrics `json:"metrics"`
}

// By computes metrics per key, sorted by run rate desc then searches desc.
func By(evs []logx.Event, key func(logx.Event) string) []Row {
	groups := map[string][]logx.Event{}
	for _, e := range evs {
		k := key(e)
		if k == "" {
			k = "(unknown)"
		}
		groups[k] = append(groups[k], e)
	}
	var rows []Row
	for k, g := range groups {
		m := Compute(g)
		if m.Searches == 0 {
			continue
		}
		rows = append(rows, Row{k, m})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].M.RunRate != rows[j].M.RunRate {
			return rows[i].M.RunRate > rows[j].M.RunRate
		}
		if rows[i].M.Searches != rows[j].M.Searches {
			return rows[i].M.Searches > rows[j].M.Searches
		}
		return rows[i].Key < rows[j].Key
	})
	return rows
}

// Week returns the ISO week label of an event.
func Week(e logx.Event) string {
	ts, err := time.Parse(time.RFC3339, e.TS)
	if err != nil {
		return ""
	}
	y, w := ts.ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

// Offenders returns the top n smuggled events by score, then by recency.
func Offenders(evs []logx.Event, n int) []logx.Event {
	var out []logx.Event
	seen := map[string]bool{}
	for _, e := range evs {
		if e.Verdict != "smuggled" || e.Query == nil {
			continue
		}
		k := strings.ToLower(*e.Query)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].TS > out[j].TS
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// ClaimMix counts claim types among unsourced claims.
func ClaimMix(evs []logx.Event) []Row {
	counts := map[string]int{}
	total := 0
	for _, e := range evs {
		if !inspected(e) {
			continue
		}
		for _, c := range e.Claims {
			if !c.Sourced {
				counts[c.Type]++
				total++
			}
		}
	}
	var rows []Row
	for k, v := range counts {
		rows = append(rows, Row{Key: k, M: Metrics{Searches: v, SearchRate: ratio(v, total)}})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].M.Searches > rows[j].M.Searches })
	return rows
}
