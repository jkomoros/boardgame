package enum

import (
	"errors"
	"strconv"
)

// Counts returns a count vector for e: one int for each of e's values, in
// Values order, holding byKey's number for that value and zero for a value
// byKey omits. That is the order a Board keyed by e stores its spaces, so the
// result can be handed straight to Board.MoveCountsTo, or stored on a
// component as an []int property tagged `enum:"<name>"`.
//
// Building the vector by key is what keeps it right when e's keys are not
// 0, 1, 2...: position in the vector is position in Values, not the key. It
// returns an error if byKey names a key that is not in e.
func Counts(e Enum, byKey map[EnumKey]int) ([]int, error) {
	if e == nil {
		return nil, errors.New("enum was nil")
	}
	values := e.Values()
	result := make([]int, len(values))
	matched := 0
	for i, key := range values {
		if count, ok := byKey[key]; ok {
			result[i] = count
			matched++
		}
	}
	if matched != len(byKey) {
		for key := range byKey {
			if !e.Valid(key) {
				return nil, errors.New(strconv.Itoa(int(key)) + " is not a value of enum " + e.Name())
			}
		}
	}
	return result, nil
}

// MustCounts is like Counts, but panics instead of returning an error. It is
// for tables of components built when the program starts, where a wrong key
// is a programming mistake.
func MustCounts(e Enum, byKey map[EnumKey]int) []int {
	result, err := Counts(e, byKey)
	if err != nil {
		panic("enum.MustCounts: " + err.Error())
	}
	return result
}
