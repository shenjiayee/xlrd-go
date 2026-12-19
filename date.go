package xlrd

import (
	"fmt"
	"math"
	"time"
)

// DateTime converts an Excel serial to a UTC wall time at millisecond precision.
// Excel dates carry no zone. Serial 60 in the 1900 system maps to February 28,
// matching xlrd's treatment of Excel's fictitious leap day.
func (b *Book) DateTime(serial float64) (time.Time, error) {
	if math.IsNaN(serial) || math.Abs(serial) > 4000000 {
		return time.Time{}, fmt.Errorf("invalid date serial %v", serial)
	}
	epoch := time.Date(1899, 12, 31, 0, 0, 0, 0, time.UTC)
	switch b.DateMode {
	case 0:
		if serial >= 60 {
			epoch = epoch.AddDate(0, 0, -1)
		}
	case 1:
		epoch = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	default:
		return time.Time{}, fmt.Errorf("invalid date mode %d", b.DateMode)
	}
	days, fraction := math.Modf(serial)
	millis := math.RoundToEven(fraction * 86400000)
	dt := epoch.AddDate(0, 0, int(days)).Add(time.Duration(millis) * time.Millisecond)
	if dt.Year() < 1 || dt.Year() > 9999 {
		return time.Time{}, fmt.Errorf("date serial %v out of range", serial)
	}
	return dt, nil
}

func builtinDate(code uint16) bool {
	return code >= 14 && code <= 22 || code >= 27 && code <= 36 || code >= 45 && code <= 47 || code >= 50 && code <= 58 || code >= 71 && code <= 81
}

// Follow xlrd's date-token heuristic. Ignore literal text, escaped and
// padding characters, colors, conditions and locale selectors.
func dateFormat(format string) bool {
	var quote, bracket, escape bool
	score := 0
	for _, c := range format {
		switch {
		case escape:
			escape = false
		case quote:
			quote = c != '"'
		case bracket:
			bracket = c != ']'
		default:
			switch c {
			case '"':
				quote = true
			case '[':
				bracket = true
			case '\\', '_', '*':
				escape = true
			case 'y', 'Y', 'm', 'M', 'd', 'D', 'h', 'H', 's', 'S':
				score++
			case '0', '#', '?':
				score--
			}
		}
	}
	return score > 0
}

type dateStyles []bool

func (styles dateStyles) number(xf uint16, value float64) Cell {
	return Cell{int(styles.kind(xf)), value}
}

func (styles dateStyles) kind(xf uint16) byte {
	if int(xf) < len(styles) && styles[xf] {
		return Date
	}
	return Number
}
