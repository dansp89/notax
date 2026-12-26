package decimal

import "testing"

func TestParse(t *testing.T) {
	for s, ok := range map[string]bool{
		"0.00": true, "9999999999999.99": true, "10": true, "10000000000000.00": false, "1.234": false,
		"": false, ".5": false, "5.": false, "-1.00": false, "+1": false, "1e3": false, "1,00": false, "NaN": false, "1/2": false,
	} {
		if _, err := Parse(s, 13, 2); (err == nil) != ok {
			t.Errorf("Parse(%q): %v", s, err)
		}
	}
}

func TestSumEquals(t *testing.T) {
	if !SumEquals("0.30", "0.10", "0.20") { // falharia com float64
		t.Error("0.10 + 0.20 deve ser exatamente 0.30")
	}
	if SumEquals("0.30", "0.10", "0.19") {
		t.Error("soma diferente aceita")
	}
}
