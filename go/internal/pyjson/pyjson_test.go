package pyjson

import "testing"

func TestFloatRepr(t *testing.T) {
	for f, want := range map[float64]string{1: "1.0", 2.5: "2.5", 1e-07: "1e-07", 1e16: "1e+16",
		123456789.125: "123456789.125", 0.0001: "0.0001", 1.5e300: "1.5e+300", 1e15: "1000000000000000.0"} {
		if got := FloatRepr(f); got != want {
			t.Errorf("FloatRepr(%v) = %q, want %q", f, got, want)
		}
	}
}

func TestLoadsKeepsOrderAndInts(t *testing.T) {
	v, err := Loads([]byte(`{"b": 1, "a": [1.0, 12345678901234567890123], "b": 2}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := Dumps(v, Default); got != `{"b": 2, "a": [1.0, 12345678901234567890123]}` {
		t.Errorf("got %s", got)
	}
}
