package enum

import (
	"reflect"
	"strings"
	"testing"
)

func TestCounts(t *testing.T) {
	sparse := NewSet().MustAdd("sparse", map[EnumKey]string{2: "Two", 10: "Ten", 5: "Five"})

	// Position follows Values order (2, 5, 10), not the key.
	got, err := Counts(sparse, map[EnumKey]int{10: 3, 2: 1})
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{1, 0, 3}; !reflect.DeepEqual(got, want) {
		t.Errorf("Counts = %v; want %v", got, want)
	}

	if got, err := Counts(sparse, nil); err != nil || !reflect.DeepEqual(got, []int{0, 0, 0}) {
		t.Errorf("Counts of nothing = %v, %v; want three zeros", got, err)
	}

	if _, err := Counts(sparse, map[EnumKey]int{2: 1, 3: 1}); err == nil || !strings.Contains(err.Error(), "3 is not a value of enum sparse") {
		t.Errorf("an unknown key gave error %v", err)
	}
	if _, err := Counts(nil, nil); err == nil {
		t.Error("a nil enum was accepted")
	}

	defer func() {
		if recover() == nil {
			t.Error("MustCounts did not panic on an unknown key")
		}
	}()
	MustCounts(sparse, map[EnumKey]int{3: 1})
}
