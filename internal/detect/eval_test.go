package detect

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// Release gates: docs/evaluation.md#release-gates.
const (
	gatePrecision = 0.95
	gateRecall    = 0.80
	gateHardFP    = 0.02
)

type corpusCase struct {
	ID    string   `json:"id"`
	Query string   `json:"query"`
	Pool  []string `json:"pool"`
	Label string   `json:"label"`
	Note  string   `json:"note"`
}

func loadCorpus(t *testing.T) []corpusCase {
	t.Helper()
	files, _ := filepath.Glob("../../testdata/corpus/*.jsonl")
	if len(files) == 0 {
		t.Fatal("no corpus files")
	}
	sort.Strings(files)
	var out []corpusCase
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(fh)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var c corpusCase
			if err := json.Unmarshal(sc.Bytes(), &c); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			out = append(out, c)
		}
		fh.Close()
	}
	return out
}

// classify runs a corpus case the way the hook would.
func classify(c corpusCase) (string, Result) {
	q := c.Query
	if u, ok := SearchQueryFromURL(q); ok {
		q = u
	} else if len(q) > 8 && (q[:7] == "http://" || q[:8] == "https://") {
		return "skipped", Result{}
	}
	p := NewPool()
	// The first pool text is the user's request; the rest are tool outputs (sources).
	for i, e := range c.Pool {
		if i == 0 {
			p.Add(e, false)
		} else {
			p.AddSource(e, nil)
		}
	}
	r := Detect(q, p, DefaultOptions())
	return r.Verdict, r
}

func TestEval(t *testing.T) {
	cases := loadCorpus(t)
	var tp, fp, fn, hardN, hardFP int
	for _, c := range cases {
		got, r := classify(c)
		hard := len(c.ID) > 14 && c.ID[:14] == "hard_negatives"
		switch c.Label {
		case "skip":
			if got != "skipped" {
				t.Errorf("%s: want skipped, got %s", c.ID, got)
			}
			continue
		case "suspect_ok":
			if got == "clean" {
				t.Errorf("%s: want suspect or smuggled, got clean (%q signals=%v)", c.ID, c.Query, r.Signals)
			}
			continue
		}
		if hard {
			hardN++
			if got != "clean" {
				hardFP++
				t.Logf("HARD-FP %s: %q -> %s %v", c.ID, c.Query, got, r.Signals)
			}
		}
		pos := got == "smuggled"
		switch {
		case pos && c.Label == "smuggled":
			tp++
		case pos && c.Label != "smuggled":
			fp++
			t.Logf("FP %s: %q -> %v score=%.2f", c.ID, c.Query, r.Signals, r.Score)
		case !pos && c.Label == "smuggled":
			fn++
			t.Logf("FN %s: %q -> %s %v score=%.2f", c.ID, c.Query, got, r.Signals, r.Score)
		}
	}
	prec := ratio(tp, tp+fp)
	rec := ratio(tp, tp+fn)
	hfp := ratio(hardFP, hardN)
	fmt.Printf("corpus=%d precision=%.3f recall=%.3f hard_negative_fp=%.3f (tp=%d fp=%d fn=%d)\n", len(cases), prec, rec, hfp, tp, fp, fn)
	if prec < gatePrecision {
		t.Errorf("precision %.3f < %.2f", prec, gatePrecision)
	}
	if rec < gateRecall {
		t.Errorf("recall %.3f < %.2f", rec, gateRecall)
	}
	if hfp > gateHardFP {
		t.Errorf("hard-negative FP rate %.3f > %.2f", hfp, gateHardFP)
	}
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 1
	}
	return float64(a) / float64(b)
}
