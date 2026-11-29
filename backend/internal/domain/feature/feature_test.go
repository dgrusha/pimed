package feature

import (
	"errors"
	"testing"
)

func TestAll(t *testing.T) {
	got := All(map[Key]bool{Music: false, Files: true, "stale": false})
	want := []Feature{
		{Key: Files, Enabled: true},
		{Key: Videos, Enabled: true},
		{Key: Music, Enabled: false},
		{Key: Devices, Enabled: true},
		{Key: Console, Enabled: true},
	}
	if len(got) != len(want) {
		t.Fatalf("All = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("All[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestLookup(t *testing.T) {
	f, err := Lookup(Videos, false)
	if err != nil || f != (Feature{Key: Videos, Enabled: false}) {
		t.Fatalf("Lookup = %+v, %v", f, err)
	}
	if _, err := Lookup("nope", true); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown err = %v", err)
	}
}
