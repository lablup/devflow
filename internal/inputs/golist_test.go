package inputs

import (
	"reflect"
	"testing"
)

func TestParseFlagsQuoting(t *testing.T) {
	got := parseFlags(`'-tags=a b' "-overlay=o.json"  -race`, nil)
	want := flags{build: []string{"-tags=a b", "-race"}, unknown: "-overlay"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := parseFlags("'-tags=a", nil); got.unknown == "" || !got.exec {
		t.Fatalf("an unterminated quote: %+v", got)
	}
}
