package tui

import "testing"

func TestMoney(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0.00"},
		{5, "0.05"},
		{99, "0.99"},
		{100, "1.00"},
		{-3820, "-38.20"},
		{124355, "1243.55"},
		{-1, "-0.01"},
		{150000, "1500.00"},
	}
	for _, c := range cases {
		if got := money(c.in); got != c.want {
			t.Errorf("money(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestParseMoney(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{"-38.20", -3820, false},
		{"38.20", 3820, false},
		{"12", 1200, false},
		{"0.99", 99, false},
		{"0.9", 90, false},
		{"+5.00", 500, false},
		{"  -1.50  ", -150, false},
		{"-0.01", -1, false},
		{"1243.55", 124355, false},
		{"", 0, true},
		{"-", 0, true},
		{"abc", 0, true},
		{"1.2.3", 0, true},
		{"1.234", 0, true},
		{"1a.00", 0, true},
	}
	for _, c := range cases {
		got, err := parseMoney(c.in)
		if c.wantErr {
			if err == nil {
				t.Errorf("parseMoney(%q) = %d, want error", c.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseMoney(%q) unexpected error: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("parseMoney(%q) = %d, want %d", c.in, got, c.want)
		}
	}
}
