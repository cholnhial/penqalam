package catalog

import "strings"

// NormalizeISBN accepts an ISBN-10 or ISBN-13 (hyphens and spaces allowed) and returns the
// ISBN-13, or false if the checksum is wrong. Book barcodes are EAN-13 codes starting 978/979.
func NormalizeISBN(s string) (string, bool) {
	var b strings.Builder
	for _, r := range strings.ToUpper(s) {
		switch {
		case r >= '0' && r <= '9', r == 'X':
			b.WriteRune(r)
		case r == '-' || r == ' ':
		default:
			return "", false
		}
	}
	d := b.String()
	switch len(d) {
	case 10:
		if !valid10(d) {
			return "", false
		}
		return to13(d), true
	case 13:
		if (strings.HasPrefix(d, "978") || strings.HasPrefix(d, "979")) && valid13(d) {
			return d, true
		}
	}
	return "", false
}

func valid10(d string) bool {
	sum := 0
	for i := 0; i < 10; i++ {
		var v int
		switch {
		case d[i] == 'X' && i == 9:
			v = 10
		case d[i] >= '0' && d[i] <= '9':
			v = int(d[i] - '0')
		default:
			return false
		}
		sum += v * (10 - i)
	}
	return sum%11 == 0
}

func valid13(d string) bool {
	sum := 0
	for i := 0; i < 13; i++ {
		if d[i] < '0' || d[i] > '9' {
			return false
		}
		v := int(d[i] - '0')
		if i%2 == 1 {
			v *= 3
		}
		sum += v
	}
	return sum%10 == 0
}

func to13(d10 string) string {
	core := "978" + d10[:9]
	sum := 0
	for i := 0; i < 12; i++ {
		v := int(core[i] - '0')
		if i%2 == 1 {
			v *= 3
		}
		sum += v
	}
	return core + string(rune('0'+(10-sum%10)%10))
}

// firstISBN13 returns the first valid ISBN in list, as ISBN-13 (13-digit ones preferred).
func firstISBN13(list []string) string {
	for _, want := range []int{13, 10} {
		for _, s := range list {
			if len(s) == want {
				if n, ok := NormalizeISBN(s); ok {
					return n
				}
			}
		}
	}
	return ""
}
