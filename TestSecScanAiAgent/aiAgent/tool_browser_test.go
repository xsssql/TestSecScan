package aiAgent

import (
	"reflect"
	"testing"
)

func TestParseCookieStringForBrowser(t *testing.T) {
	got := parseCookieString("sessionid=abc123; token=x")
	want := []HeaderPair{{Name: "sessionid", Value: "abc123"}, {Name: "token", Value: "x"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseCookieString = %+v, want %+v", got, want)
	}
}

func TestParseHeaderLinesToMapForBrowser(t *testing.T) {
	got := parseHeaderLinesToMap(parseHeaderLines("X-Auth: 1\nUser-Agent: UA"))
	want := map[string]string{"X-Auth": "1", "User-Agent": "UA"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("map = %+v, want %+v", got, want)
	}
}
