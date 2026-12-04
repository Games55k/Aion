package model

import (
	"strings"
	"time"
)

var monthDays = [13]int{0, 31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31}

func isLeapYear(year int) bool {
	return (year%4 == 0 && year%100 != 0) || year%400 == 0
}

func validCalendarYMD(year, month, day int) bool {
	if month < 1 || month > 12 || day < 1 {
		return false
	}
	maxDay := monthDays[month]
	if month == 2 && isLeapYear(year) {
		maxDay = 29
	}
	return day <= maxDay
}

func parseDigits2(s string) (int, bool) {
	a, b := s[0]-'0', s[1]-'0'
	if a > 9 || b > 9 {
		return 0, false
	}
	return int(a)*10 + int(b), true
}

func parseDigits4(s string) (int, bool) {
	a, b, c, d := s[0]-'0', s[1]-'0', s[2]-'0', s[3]-'0'
	if a > 9 || b > 9 || c > 9 || d > 9 {
		return 0, false
	}
	return int(a)*1000 + int(b)*100 + int(c)*10 + int(d), true
}

func parseNanoFrac(frac string) (int, bool) {
	if len(frac) == 0 || len(frac) > 9 {
		return 0, false
	}
	val := 0
	for i := 0; i < len(frac); i++ {
		d := frac[i] - '0'
		if d > 9 {
			return 0, false
		}
		val = val*10 + int(d)
	}
	for i := len(frac); i < 9; i++ {
		val *= 10
	}
	return val, true
}

// ParseTimestamp parses an RFC3339Nano timestamp with a zero-allocation fast path
// for canonical UTC timestamps (YYYY-MM-DDTHH:MM:SS[.nnnnnnnnn]Z).
func ParseTimestamp(raw string) (time.Time, error) {
	if len(raw) >= 20 && len(raw) <= 30 &&
		raw[4] == '-' && raw[7] == '-' && raw[10] == 'T' &&
		raw[13] == ':' && raw[16] == ':' && raw[len(raw)-1] == 'Z' {
		year, okY := parseDigits4(raw[0:4])
		month, okM := parseDigits2(raw[5:7])
		day, okD := parseDigits2(raw[8:10])
		hour, okH := parseDigits2(raw[11:13])
		minute, okMi := parseDigits2(raw[14:16])
		sec, okS := parseDigits2(raw[17:19])
		if okY && okM && okD && okH && okMi && okS &&
			validCalendarYMD(year, month, day) &&
			hour <= 23 && minute <= 59 && sec <= 59 {
			if len(raw) == 20 {
				return time.Date(year, time.Month(month), day, hour, minute, sec, 0, time.UTC), nil
			}
			if raw[19] == '.' && len(raw) >= 22 {
				if nsec, ok := parseNanoFrac(raw[20 : len(raw)-1]); ok {
					return time.Date(year, time.Month(month), day, hour, minute, sec, nsec, time.UTC), nil
				}
			}
		}
	}
	return time.Parse(time.RFC3339Nano, raw)
}

// ValidCalendarDate reports whether raw (exact YYYY-MM-DD, no leading/trailing spaces)
// is a real Gregorian calendar date without allocating or consulting local timezone data.
func ValidCalendarDate(raw string) bool {
	if len(raw) != 10 || raw[4] != '-' || raw[7] != '-' {
		return false
	}
	year, okY := parseDigits4(raw[0:4])
	month, okM := parseDigits2(raw[5:7])
	day, okD := parseDigits2(raw[8:10])
	return okY && okM && okD && validCalendarYMD(year, month, day)
}

// ContainsFold reports whether strings.ToLower(s) contains lowerQuery.
// Callers must pass an already-lowercased lowerQuery. It avoids allocating
// lowercased copies when s is pure ASCII.
func ContainsFold(s, lowerQuery string) bool {
	if lowerQuery == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), lowerQuery)
		}
	}
	if len(s) < len(lowerQuery) {
		return false
	}
	for i := 0; i < len(lowerQuery); i++ {
		if lowerQuery[i] >= 0x80 {
			return false
		}
	}
	qLen := len(lowerQuery)
	q0 := lowerQuery[0]
	limit := len(s) - qLen
	for i := 0; i <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != q0 {
			continue
		}
		matched := true
		for j := 1; j < qLen; j++ {
			sc := s[i+j]
			if sc >= 'A' && sc <= 'Z' {
				sc += 'a' - 'A'
			}
			if sc != lowerQuery[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}
