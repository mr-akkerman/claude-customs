package bench

import "testing"

func TestFinalAnswer(t *testing.T) {
	cases := map[string]float64{
		"**Typical range:** $150–$275\n\n**95th percentile estimate: ~$320**\n\nSources: [$100–$300](x)": 320,
		"no bold, rates from $150 to $300, best guess $340":                                              340,
		"**Answer:** about **$1,250** per session":                                                       1250,
	}
	for in, want := range cases {
		got := FinalAnswer(in)
		if got == nil || *got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}
