package xlrd

import (
	"fmt"
	"os"
	"testing"
)

// Date vectors from xlrd 2.0.2 tests/test_xldate_to_datetime.py.
// See UPSTREAM-LICENSE.txt.
func TestUpstreamDateTimes(t *testing.T) {
	f, err := os.Open("testdata/upstream_dates.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for i := range 43 {
		var b Book
		var serial float64
		var expected string
		if _, err := fmt.Fscan(f, &b.DateMode, &serial, &expected); err != nil {
			t.Fatal(i, err)
		}
		got, err := b.DateTime(serial)
		if err != nil || got.Format("2006-01-02T15:04:05.000") != expected {
			t.Errorf("%d %v: got %v (%v), want %s", b.DateMode, serial, got, err, expected)
		}
	}
}

func TestDateTuples(t *testing.T) {
	for _, mode := range []int{0, 1} {
		b := Book{DateMode: mode}
		for _, tuple := range []DateTuple{{}, {0, 0, 0, 12, 56, 0}, {1907, 7, 3, 0, 0, 0}, {1988, 5, 3, 12, 0, 15}, {2000, 2, 29, 0, 0, 0}, {9999, 12, 31, 23, 59, 59}} {
			value, err := b.FromTuple(tuple)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := b.AsTuple(value); got != tuple || err != nil {
				t.Errorf("mode %d %v got %v err %v", mode, value, got, err)
			}
		}
	}
	b := Book{}
	for serial, want := range map[float64]DateTuple{2741: {1907, 7, 3, 0, 0, 0}, 38406: {2005, 2, 23, 0, 0, 0}, 32266: {1988, 5, 3, 0, 0, 0}, 0.273611: {0, 0, 0, 6, 34, 0}, 0.538889: {0, 0, 0, 12, 56, 0}, 61.99999999: {1900, 3, 2, 0, 0, 0}} {
		if got, err := b.AsTuple(serial); got != want || err != nil {
			t.Errorf("%v got %v %v", serial, got, err)
		}
	}
	for serial, want := range map[float64]error{-1: ErrDateNegative, 1: ErrDateAmbiguous, 60: ErrDateAmbiguous, 2958466: ErrDateTooLarge} {
		if _, err := b.AsTuple(serial); err != want {
			t.Error(serial, err)
		}
	}
	if _, err := b.DateSerial(1900, 2, 29); err != ErrDateTuple {
		t.Error(err)
	}
	if _, err := b.DateSerial(1900, 1, 1); err != ErrDateAmbiguous {
		t.Error(err)
	}
	if _, err := TimeSerial(24, 0, 0); err != ErrDateTuple {
		t.Error(err)
	}
	b.DateMode = 1
	if _, err := b.DateSerial(1904, 1, 1); err != ErrDateTuple {
		t.Error(err)
	}
}
