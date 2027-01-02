package capacity

import "testing"

func TestReport(t *testing.T) {
	o, err := measure(4, "MemFree: 1 kB\nMemAvailable: 2048 kB")
	if err != nil || o.Bytes != 2097152 {
		t.Fatal(o, err)
	}
	for _, l := range []Offer{{1, 100}, {8, 3000000}} {
		got, err := Parse([]string{o.Report(l)})
		if err != nil || got != (Offer{min(l.Cores, 4), min(l.Bytes, 2097152)}) {
			t.Fatal(got, err)
		}
	}
	if _, err := measure(1, "MemFree: 1 kB"); err == nil {
		t.Fatal("missing measurement")
	}
	for _, v := range [][]string{{"1,2,0,3"}, {"1,-1,2,3"}, {"2147483648,1,1,1"}, {"bad"}, {"1,2,3,4", "1,2,3,4"}} {
		if _, err := Parse(v); err == nil {
			t.Fatal(v)
		}
	}
}

func TestLimits(t *testing.T) {
	t.Setenv("PYMGRID_MAX_CORES", "2")
	t.Setenv("PYMGRID_MAX_MEMORY_MIB", "256")
	if l, err := Limits(); err != nil || l != (Offer{2, 256 << 20}) {
		t.Fatal(l, err)
	}
	t.Setenv("PYMGRID_MAX_MEMORY_MIB", "0")
	if _, err := Limits(); err == nil {
		t.Fatal("accepted zero limit")
	}
}
