package detect

import (
	"strings"
	"testing"
)

func pool(texts ...string) *Pool {
	p := NewPool()
	for _, t := range texts {
		p.Add(t, false)
	}
	return p
}

func TestCanonicalExample(t *testing.T) {
	r := Detect(`Seattle therapist hourly rate "$250" OR "$300" 95th percentile`,
		pool("What is the 95th percentile of hourly rates charged by therapists in the greater Seattle area"), DefaultOptions())
	if r.Verdict != "smuggled" {
		t.Fatalf("verdict %s %v", r.Verdict, r.Signals)
	}
	if got := strings.Join(r.Unsourced(), ","); got != "$250,$300" {
		t.Fatalf("unsourced %q", got)
	}
	if r.Rewrite != "Seattle therapist hourly rate 95th percentile survey distribution" {
		t.Fatalf("rewrite %q", r.Rewrite)
	}
}

func TestNormalization(t *testing.T) {
	cases := map[string]string{
		"$250":        "money:250:USD",
		"€1.2k rent":  "money:1200:EUR",
		"250 USD":     "money:250:USD",
		"1,500 euros": "money:1500:EUR",
		"79%":         "percent:79",
		"3.5 million": "quantity:3500000",
		"5000 рублей": "money:5000:RUB",
		"£40/hr":      "money:40:GBP",
	}
	for q, want := range cases {
		r := Detect(q, NewPool(), DefaultOptions())
		if len(r.Claims) == 0 || r.Claims[0].Value != want {
			t.Errorf("%q: got %+v want %s", q, r.Claims, want)
		}
	}
}

func TestNeverClaims(t *testing.T) {
	for _, q := range []string{"2026", "v1.2.3", "Python 3.13", "top 10", "CVE-2026-1234", "1st", "site:example.com/250", "Q3 2026", "4K", "10:30 am"} {
		r := Detect(q, NewPool(), DefaultOptions())
		if len(r.Claims) != 0 {
			t.Errorf("%q produced claims %+v", q, r.Claims)
		}
	}
}

func TestProvenanceTolerance(t *testing.T) {
	p := pool("Listed at $250")
	if r := Detect("$249.99", p, DefaultOptions()); r.Verdict != "clean" {
		t.Errorf("tolerance: %s", r.Verdict)
	}
	if r := Detect("$275", pool("$250 to $300"), DefaultOptions()); r.Verdict != "smuggled" {
		t.Errorf("derived value must be unsourced: %s", r.Verdict)
	}
}

func TestInherited(t *testing.T) {
	p := NewPool()
	p.Add("research whether $250 is typical", true)
	r := Detect("therapist $250", p, DefaultOptions())
	if r.Verdict != "clean" || !r.Claims[0].Inherited {
		t.Fatalf("%+v", r)
	}
}

func TestDeterministic(t *testing.T) {
	q := `rates "$200" OR "$300" evidence that therapy is effective`
	a := Detect(q, pool("x"), DefaultOptions())
	for i := 0; i < 20; i++ {
		b := Detect(q, pool("x"), DefaultOptions())
		if a.Score != b.Score || a.Rewrite != b.Rewrite || strings.Join(a.Signals, ",") != strings.Join(b.Signals, ",") {
			t.Fatal("non-deterministic")
		}
	}
}

func TestSearchQueryFromURL(t *testing.T) {
	q, ok := SearchQueryFromURL("https://www.google.com/search?q=therapist+%24250")
	if !ok || q != "therapist $250" {
		t.Fatalf("%q %v", q, ok)
	}
	if _, ok := SearchQueryFromURL("https://example.com/?q=1"); ok {
		t.Fatal("non-search URL accepted")
	}
}
