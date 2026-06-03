package tui

import "fmt"

// money formats an integer amount in minor units (cents) as a decimal string
// with two fractional digits, e.g. -3820 -> "-38.20", 124355 -> "1243.55".
// Negative amounts are prefixed with a single minus sign.
func money(minor int64) string {
	neg := minor < 0
	if neg {
		minor = -minor
	}
	s := fmt.Sprintf("%d.%02d", minor/100, minor%100)
	if neg {
		return "-" + s
	}
	return s
}

// parseMoney converts a decimal amount string (e.g. "-38.20", "12", "0.99")
// into an int64 number of minor units (cents). It accepts an optional leading
// sign, an integer part, and up to two fractional digits. Surrounding spaces
// are ignored.
func parseMoney(s string) (int64, error) {
	orig := s
	// Trim spaces.
	for len(s) > 0 && (s[0] == ' ' || s[0] == '\t') {
		s = s[1:]
	}
	for len(s) > 0 && (s[len(s)-1] == ' ' || s[len(s)-1] == '\t') {
		s = s[:len(s)-1]
	}
	if s == "" {
		return 0, fmt.Errorf("empty amount")
	}

	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	if s == "" {
		return 0, fmt.Errorf("invalid amount %q", orig)
	}

	intPart := s
	fracPart := ""
	for i := 0; i < len(s); i++ {
		if s[i] == '.' || s[i] == ',' {
			intPart = s[:i]
			fracPart = s[i+1:]
			break
		}
	}

	var intVal int64
	if intPart != "" {
		if _, err := fmt.Sscanf(intPart, "%d", &intVal); err != nil {
			return 0, fmt.Errorf("invalid amount %q", orig)
		}
		// Reject any non-digit characters that Sscanf may have skipped.
		for i := 0; i < len(intPart); i++ {
			if intPart[i] < '0' || intPart[i] > '9' {
				return 0, fmt.Errorf("invalid amount %q", orig)
			}
		}
	}

	// Normalize the fractional part to exactly two digits.
	switch len(fracPart) {
	case 0:
		fracPart = "00"
	case 1:
		fracPart += "0"
	case 2:
		// ok
	default:
		return 0, fmt.Errorf("invalid amount %q: too many fractional digits", orig)
	}
	var fracVal int64
	for i := 0; i < len(fracPart); i++ {
		if fracPart[i] < '0' || fracPart[i] > '9' {
			return 0, fmt.Errorf("invalid amount %q", orig)
		}
		fracVal = fracVal*10 + int64(fracPart[i]-'0')
	}

	total := intVal*100 + fracVal
	if neg {
		total = -total
	}
	return total, nil
}
