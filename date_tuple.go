package xlrd

import (
	"errors"
	"math"
	"time"
)

var (
	ErrDateMode      = errors.New("xlrd: invalid date mode")
	ErrDateNegative  = errors.New("xlrd: negative serial date")
	ErrDateAmbiguous = errors.New("xlrd: ambiguous 1900 date")
	ErrDateTooLarge  = errors.New("xlrd: serial date outside year 9999")
	ErrDateTuple     = errors.New("xlrd: invalid date or time components")
)

// DateTuple 对应 xlrd.xldate_as_tuple。纯时间的年月日为零，精度为秒。
type DateTuple struct{ Year, Month, Day, Hour, Minute, Second int }

// AsTuple 对 1900 系统的 1 至 60 日返回歧义错误，与 DateTime 的兼容转换不同。
func (b *Book) AsTuple(serial float64) (DateTuple, error) {
	var result DateTuple
	if b.DateMode != 0 && b.DateMode != 1 {
		return result, ErrDateMode
	}
	if serial < 0 {
		return result, ErrDateNegative
	}
	if math.IsNaN(serial) || serial >= 2958466 {
		return result, ErrDateTooLarge
	}
	days, fraction := math.Modf(serial)
	seconds := int(math.RoundToEven(fraction * 86400))
	if seconds == 86400 {
		days++
		seconds = 0
	}
	if days >= 2958466-float64(1462*b.DateMode) {
		return result, ErrDateTooLarge
	}
	if days != 0 {
		if b.DateMode == 0 && days < 61 {
			return result, ErrDateAmbiguous
		}
		dt, err := b.DateTime(days)
		if err != nil {
			return result, err
		}
		result.Year, result.Month, result.Day = dt.Year(), int(dt.Month()), dt.Day()
	}
	result.Hour, result.Minute, result.Second = seconds/3600, seconds/60%60, seconds%60
	return result, nil
}

// DateSerial 将公历日期转换为工作簿中的日序号，零日期供纯时间使用。
func (b *Book) DateSerial(year, month, day int) (float64, error) {
	if b.DateMode != 0 && b.DateMode != 1 {
		return 0, ErrDateMode
	}
	if year == 0 && month == 0 && day == 0 {
		return 0, nil
	}
	if year < 1900 || year > 9999 || month < 1 || month > 12 || day < 1 || day > 31 {
		return 0, ErrDateTuple
	}
	dt := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if dt.Day() != day {
		return 0, ErrDateTuple
	}
	epoch := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	days := (dt.Unix()-epoch.Unix())/86400 - int64(1462*b.DateMode)
	if days <= 0 {
		return 0, ErrDateTuple
	}
	if b.DateMode == 0 && days < 61 {
		return 0, ErrDateAmbiguous
	}
	return float64(days), nil
}

// TimeSerial 返回时间占一天的比例。
func TimeSerial(hour, minute, second int) (float64, error) {
	if hour < 0 || hour >= 24 || minute < 0 || minute >= 60 || second < 0 || second >= 60 {
		return 0, ErrDateTuple
	}
	return ((float64(second)/60+float64(minute))/60 + float64(hour)) / 24, nil
}

// FromTuple 对应 xlrd.xldate_from_datetime_tuple。
func (b *Book) FromTuple(t DateTuple) (float64, error) {
	days, err := b.DateSerial(t.Year, t.Month, t.Day)
	if err != nil {
		return 0, err
	}
	fraction, err := TimeSerial(t.Hour, t.Minute, t.Second)
	if err != nil {
		return 0, err
	}
	return days + fraction, nil
}
