package nodirectives

type testOnlyState struct {
	Count int
}

var _ = testOnlyState{}
