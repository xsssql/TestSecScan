package aiAgent

import (
	"reflect"
	"testing"
)

func TestParseHeaderLines(t *testing.T) {
	got := parseHeaderLines("User-Agent: UA/1.0\nAccept: */*\n\n坏行没有冒号\nX-A: 1")
	want := []HeaderPair{
		{Name: "User-Agent", Value: "UA/1.0"},
		{Name: "Accept", Value: "*/*"},
		{Name: "X-A", Value: "1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseHeaderLines = %+v, want %+v", got, want)
	}
}

func TestMergeHeaderPairsOverride(t *testing.T) {
	base := parseHeaderLines("A: 1\nB: 2")
	override := parseHeaderLines("B: 9\nC: 3")
	got := mergeHeaderPairs(base, override)
	want := []HeaderPair{{Name: "A", Value: "1"}, {Name: "B", Value: "9"}, {Name: "C", Value: "3"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeHeaderPairs = %+v, want %+v", got, want)
	}
}

func TestHeaderPairsToText(t *testing.T) {
	got := headerPairsToText([]HeaderPair{{Name: "A", Value: "1"}, {Name: "B", Value: "2"}})
	if got != "A: 1\nB: 2" {
		t.Fatalf("headerPairsToText = %q", got)
	}
}

func TestParseCookieString(t *testing.T) {
	got := parseCookieString("sid=abc; token=x y; 空值")
	want := []HeaderPair{{Name: "sid", Value: "abc"}, {Name: "token", Value: "x y"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseCookieString = %+v, want %+v", got, want)
	}
}
