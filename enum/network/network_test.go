package network

import (
	"fmt"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"testing"

	"github.com/jkomoros/boardgame/enum"
	"github.com/workfit/tester/assert"
)

// nodeEnum returns an enum with count values, keyed 0 to count-1.
func nodeEnum(count int) enum.Enum {
	values := make(map[enum.EnumKey]string, count)
	for i := 0; i < count; i++ {
		values[enum.EnumKey(i)] = "node" + strconv.Itoa(i)
	}
	return enum.NewSet().MustAdd("nodes", values)
}

func link(a, b, length int) Link {
	return Link{A: enum.EnumKey(a), B: enum.EnumKey(b), Length: length}
}

func keys(vals ...int) []enum.EnumKey {
	result := make([]enum.EnumKey, len(vals))
	for i, v := range vals {
		result[i] = enum.EnumKey(v)
	}
	return result
}

func all(Edge) bool { return true }

func TestNewRejectsBadTables(t *testing.T) {
	nodes := nodeEnum(3)

	_, err := New(nil, nil)
	assert.For(t).ThatActual(err).IsNotNil()

	_, err = New(nodes, []Link{link(0, 3, 1)})
	assert.For(t).ThatActual(err).IsNotNil()

	_, err = New(nodes, []Link{link(7, 1, 1)})
	assert.For(t).ThatActual(err).IsNotNil()

	_, err = New(nodes, []Link{link(1, 1, 1)})
	assert.For(t).ThatActual(err).IsNotNil()

	_, err = New(nodes, []Link{link(0, 1, -1)})
	assert.For(t).ThatActual(err).IsNotNil()

	n, err := New(nodes, nil)
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(n.NumEdges()).Equals(0)
}

func TestAccessors(t *testing.T) {
	// 0 ==== 1 ---- 2, with two parallel links between 0 and 1 (one
	// declared backwards).
	links := []Link{link(0, 1, 3), link(1, 2, 0), link(1, 0, 4)}
	n := MustNew(nodeEnum(4), links)

	assert.For(t).ThatActual(n.NumEdges()).Equals(3)

	a, b := n.Ends(2)
	assert.For(t).ThatActual(a).Equals(enum.EnumKey(1))
	assert.For(t).ThatActual(b).Equals(enum.EnumKey(0))

	assert.For(t).ThatActual(n.Length(0)).Equals(3)
	assert.For(t).ThatActual(n.Length(1)).Equals(1)

	assert.For(t).ThatActual(n.Incident(1)).Equals([]Edge{0, 1, 2})
	assert.For(t).ThatActual(n.Incident(2)).Equals([]Edge{1})
	assert.For(t).ThatActual(len(n.Incident(3))).Equals(0)

	assert.For(t).ThatActual(n.Parallel(0)).Equals([]Edge{2})
	assert.For(t).ThatActual(n.Parallel(2)).Equals([]Edge{0})
	assert.For(t).ThatActual(len(n.Parallel(1))).Equals(0)

	//The table is copied, and results are the caller's to change.
	links[0].Length = 99
	assert.For(t).ThatActual(n.Length(0)).Equals(3)
	n.Incident(1)[0] = 2
	assert.For(t).ThatActual(n.Incident(1)).Equals([]Edge{0, 1, 2})
}

func TestNodesNeedNotBeDense(t *testing.T) {
	nodes := enum.NewSet().MustAdd("sparse", map[enum.EnumKey]string{
		10: "ten",
		20: "twenty",
		35: "thirty-five",
	})
	n := MustNew(nodes, []Link{{A: 35, B: 10}, {A: 10, B: 20}})

	assert.For(t).ThatActual(n.Incident(10)).Equals([]Edge{0, 1})
	assert.For(t).ThatActual(n.Where(all).Joins(35, 20)).IsTrue()

	trail, err := n.Where(all).LongestTrail()
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(trail).Equals(Trail{Start: 20, Edges: []Edge{1, 0}, Length: 2})
}

func panics(f func()) (panicked bool) {
	defer func() {
		if recover() != nil {
			panicked = true
		}
	}()
	f()
	return false
}

func TestOutOfRangePanics(t *testing.T) {
	n := MustNew(nodeEnum(2), []Link{link(0, 1, 1)})
	v := n.Where(all)

	for name, f := range map[string]func(){
		"Ends":         func() { n.Ends(1) },
		"Length":       func() { n.Length(-1) },
		"Parallel":     func() { n.Parallel(1) },
		"Incident":     func() { n.Incident(2) },
		"Only":         func() { n.Only(0, -1) },
		"Joins":        func() { v.Joins(0, 2) },
		"LongestTrail": func() { v.LongestTrail(2) },
	} {
		assert.For(t, name).ThatActual(panics(f)).IsTrue()
	}
}

func TestWhereCallsIncludeOncePerEdgeInOrder(t *testing.T) {
	n := MustNew(nodeEnum(3), []Link{link(0, 1, 1), link(1, 2, 1), link(0, 2, 1)})

	var calls []Edge
	owner := []int{0, 1, 0}
	v := n.Where(func(e Edge) bool {
		calls = append(calls, e)
		return owner[e] == 0
	})
	assert.For(t).ThatActual(calls).Equals([]Edge{0, 1, 2})

	//The view is a snapshot: changing what the predicate read changes
	//nothing, and no query calls it again.
	owner[1] = 0
	assert.For(t).ThatActual(v.Joins(0, 2)).IsTrue()
	assert.For(t).ThatActual(v.Joins(0, 1)).IsTrue()
	trail, err := v.LongestTrail()
	assert.For(t).ThatActual(err).IsNil()
	assert.For(t).ThatActual(trail.Edges).Equals([]Edge{0, 2})
	assert.For(t).ThatActual(len(calls)).Equals(3)
}

func TestJoins(t *testing.T) {
	// 0 ==== 1 ---- 2      3 ---- 4
	n := MustNew(nodeEnum(6), []Link{
		link(0, 1, 1), // 0
		link(0, 1, 1), // 1: twin of 0
		link(1, 2, 1), // 2
		link(3, 4, 1), // 3
	})

	whole := n.Where(all)
	assert.For(t).ThatActual(whole.Joins(0, 2)).IsTrue()
	assert.For(t).ThatActual(whole.Joins(2, 0)).IsTrue()
	assert.For(t).ThatActual(whole.Joins(0, 3)).IsFalse()
	assert.For(t).ThatActual(whole.Joins(5, 5)).IsTrue()
	assert.For(t).ThatActual(whole.Joins(5, 0)).IsFalse()

	//Owning one of a pair of twins is enough; owning neither is not.
	assert.For(t).ThatActual(n.Only(1, 2).Joins(0, 2)).IsTrue()
	assert.For(t).ThatActual(n.Only(2, 3).Joins(0, 2)).IsFalse()
	assert.For(t).ThatActual(n.Only().Joins(0, 1)).IsFalse()
	assert.For(t).ThatActual(n.Only(2, 2, 2).Joins(1, 2)).IsTrue()
}

func TestLongestTrail(t *testing.T) {
	tests := []struct {
		description string
		nodes       int
		links       []Link
		only        []Edge //nil means every edge
		breaks      []enum.EnumKey
		expected    Trail
	}{
		{
			description: "no edges",
			nodes:       3,
			expected:    Trail{},
		},
		{
			description: "a line is walked from its lower end",
			nodes:       3,
			links:       []Link{link(2, 1, 1), link(1, 0, 1)},
			expected:    Trail{Start: 0, Edges: []Edge{1, 0}, Length: 2},
		},
		{
			description: "length is summed, not counted",
			nodes:       5,
			// 0 -1- 1 -1- 2 ; 3 -5- 4
			links:    []Link{link(0, 1, 1), link(1, 2, 1), link(3, 4, 5)},
			expected: Trail{Start: 3, Edges: []Edge{2}, Length: 5},
		},
		{
			description: "a node may be revisited, an edge may not",
			nodes:       4,
			// a triangle 0,1,2 with a tail 2-3
			links:    []Link{link(0, 1, 1), link(1, 2, 1), link(2, 0, 1), link(2, 3, 1)},
			expected: Trail{Start: 2, Edges: []Edge{1, 0, 2, 3}, Length: 4},
		},
		{
			description: "a fork takes the longer branch",
			nodes:       4,
			// a star on 0 with arms of 1, 2 and 3
			links:    []Link{link(0, 1, 1), link(0, 2, 2), link(0, 3, 3)},
			expected: Trail{Start: 2, Edges: []Edge{1, 2}, Length: 5},
		},
		{
			description: "parallel twins make a loop",
			nodes:       3,
			links:       []Link{link(0, 1, 2), link(0, 1, 2), link(1, 2, 1)},
			expected:    Trail{Start: 1, Edges: []Edge{0, 1, 2}, Length: 5},
		},
		{
			description: "only the view's edges count",
			nodes:       4,
			links:       []Link{link(0, 1, 1), link(1, 2, 1), link(2, 3, 1)},
			only:        []Edge{0, 2},
			expected:    Trail{Start: 0, Edges: []Edge{0}, Length: 1},
		},
		{
			description: "equal trails in separate groups: the lower start wins",
			nodes:       6,
			// a star on 4 whose best is 3-4-5, and a lone edge 1-2 as long
			links:    []Link{link(4, 0, 1), link(4, 3, 5), link(4, 5, 5), link(1, 2, 10)},
			expected: Trail{Start: 1, Edges: []Edge{3}, Length: 10},
		},
		{
			description: "a break cuts a line in two",
			nodes:       5,
			links:       []Link{link(0, 1, 1), link(1, 2, 1), link(2, 3, 1), link(3, 4, 1)},
			breaks:      keys(1),
			expected:    Trail{Start: 1, Edges: []Edge{1, 2, 3}, Length: 3},
		},
		{
			description: "a trail may start at a break but not come back through it",
			nodes:       3,
			// a triangle; from the break 0 the whole loop can be walked,
			// ending back on 0
			links:    []Link{link(0, 1, 1), link(1, 2, 1), link(2, 0, 1)},
			breaks:   keys(0),
			expected: Trail{Start: 0, Edges: []Edge{0, 1, 2}, Length: 3},
		},
		{
			description: "a break on a loop with a tail stops the tail being reached",
			nodes:       4,
			// triangle 0,1,2 with tail 0-3, break on 0: the loop can end on
			// 0 but not carry on down the tail
			links:    []Link{link(0, 1, 1), link(1, 2, 1), link(2, 0, 1), link(0, 3, 1)},
			breaks:   keys(0),
			expected: Trail{Start: 0, Edges: []Edge{0, 1, 2}, Length: 3},
		},
		{
			description: "a break that touches none of the view's edges changes nothing",
			nodes:       4,
			links:       []Link{link(0, 1, 1), link(1, 2, 1)},
			breaks:      keys(3),
			expected:    Trail{Start: 0, Edges: []Edge{0, 1}, Length: 2},
		},
	}

	for _, test := range tests {
		n := MustNew(nodeEnum(test.nodes), test.links)
		v := n.Where(all)
		if test.only != nil {
			v = n.Only(test.only...)
		}
		trail, err := v.LongestTrail(test.breaks...)
		assert.For(t, test.description).ThatActual(err).IsNil()
		assert.For(t, test.description).ThatActual(trail).Equals(test.expected)
	}
}

// firstLongest is the tie-break contract written out the slow way: list
// every trail, then pick the longest, breaking ties by Start and then by
// Edges element by element.
func firstLongest(v *View, breaks []enum.EnumKey) Trail {
	n := v.net
	isBreak := make(map[int]bool)
	for _, b := range breaks {
		isBreak[n.nodeIndex(b)] = true
	}
	var best Trail
	used := make([]bool, len(n.links))
	var path []Edge
	var extend func(start, cur, length int)
	extend = func(start, cur, length int) {
		if len(path) > 0 {
			candidate := Trail{Start: n.keys[start], Edges: slices.Clone(path), Length: length}
			better := candidate.Length > best.Length
			if candidate.Length == best.Length {
				if candidate.Start != best.Start {
					better = candidate.Start < best.Start
				} else {
					better = slices.Compare(candidate.Edges, best.Edges) < 0
				}
			}
			if better {
				best = candidate
			}
			if isBreak[cur] {
				return
			}
		}
		//Deliberately not in ascending order, so that the oracle owes
		//nothing to the order it happens to search in.
		for i := len(n.incident[cur]) - 1; i >= 0; i-- {
			e := n.incident[cur][i]
			if !v.in[e] || used[e] {
				continue
			}
			used[e] = true
			path = append(path, e)
			extend(start, n.otherEnd(e, cur), length+n.lengths[e])
			path = path[:len(path)-1]
			used[e] = false
		}
	}
	for start := len(n.keys) - 1; start >= 0; start-- {
		extend(start, start, 0)
	}
	return best
}

func TestLongestTrailMatchesContractOnRandomNetworks(t *testing.T) {
	r := rand.New(rand.NewSource(20270101))
	shortcuts := 0
	for i := 0; i < 3000; i++ {
		nodeCount := 2 + r.Intn(6)
		//Few enough that the unpruned search stays inside the budget.
		links := make([]Link, r.Intn(9))
		for j := range links {
			a := r.Intn(nodeCount)
			b := r.Intn(nodeCount - 1)
			if b >= a {
				b++
			}
			//Mostly short, equal lengths, so that ties are common.
			links[j] = link(a, b, r.Intn(3))
		}
		n := MustNew(nodeEnum(nodeCount), links)
		v := n.Where(func(Edge) bool { return r.Intn(5) > 0 })
		var breaks []enum.EnumKey
		if r.Intn(2) == 0 {
			for node := 0; node < nodeCount; node++ {
				if r.Intn(4) == 0 {
					breaks = append(breaks, enum.EnumKey(node))
				}
			}
		}
		description := fmt.Sprintf("case %d: links %v in %v breaks %v", i, links, v.in, breaks)

		expected := firstLongest(v, breaks)

		pruned := newTrailSearch(v, breaks)
		assert.For(t, description).ThatActual(pruned.run()).IsNil()
		assert.For(t, description, "pruned").ThatActual(pruned.result()).Equals(expected)

		plain := newTrailSearch(v, breaks)
		plain.noPrune = true
		assert.For(t, description).ThatActual(plain.run()).IsNil()
		assert.For(t, description, "unpruned").ThatActual(plain.result()).Equals(expected)

		if pruned.steps > plain.steps {
			t.Errorf("%s: pruning cost steps: %d > %d", description, pruned.steps, plain.steps)
		}
		for _, target := range pruned.componentTargets() {
			if target > 0 {
				shortcuts++
				break
			}
		}
	}
	//Guard the test itself: it must exercise the walk-it-whole shortcut.
	assert.For(t).ThatActual(shortcuts > 200).IsTrue()
}

// routeMap is a map in the shape of a route-claiming game's: 24 cities in a
// 4 by 6 lattice, every neighbouring pair linked, and seven of the links
// doubled, for 45 links of length 1 to 6.
func routeMap() *Network {
	const rows, cols = 4, 6
	var links []Link
	add := func(a, b int) {
		length := 1 + (a*7+b*3)%6
		links = append(links, link(a, b, length))
		if len(links)%6 == 1 {
			links = append(links, link(a, b, length))
		}
	}
	for row := 0; row < rows; row++ {
		for col := 0; col < cols; col++ {
			node := row*cols + col
			if col+1 < cols {
				add(node, node+1)
			}
			if row+1 < rows {
				add(node, node+cols)
			}
		}
	}
	return MustNew(nodeEnum(rows*cols), links[:45])
}

// hexBoard is the vertices and edges of a board of 19 hexes in the usual
// 3-4-5-4-3 arrangement: 54 vertices and 72 edges, every length 1.
func hexBoard() *Network {
	type point struct{ x, y int }
	index := make(map[point]int)
	nodeFor := func(x, y float64) int {
		p := point{int(math.Round(x * 1000)), int(math.Round(y * 1000))}
		if _, ok := index[p]; !ok {
			index[p] = len(index)
		}
		return index[p]
	}
	seen := make(map[[2]int]bool)
	var links []Link
	for q := -2; q <= 2; q++ {
		for r := -2; r <= 2; r++ {
			if q+r < -2 || q+r > 2 {
				continue
			}
			centerX := math.Sqrt(3) * (float64(q) + float64(r)/2)
			centerY := 1.5 * float64(r)
			var corners [6]int
			for i := range corners {
				angle := math.Pi/180*60*float64(i) + math.Pi/6
				corners[i] = nodeFor(centerX+math.Cos(angle), centerY+math.Sin(angle))
			}
			for i := range corners {
				a, b := corners[i], corners[(i+1)%6]
				if a > b {
					a, b = b, a
				}
				if !seen[[2]int{a, b}] {
					seen[[2]int{a, b}] = true
					links = append(links, link(a, b, 1))
				}
			}
		}
	}
	return MustNew(nodeEnum(len(index)), links)
}

// growOwned returns a view of a connected clump of edges grown outward from
// one edge, the way a player's holdings grow, stopping at maxEdges edges or
// when the next would take it past maxLength in total.
func growOwned(n *Network, r *rand.Rand, maxEdges, maxLength int) *View {
	owned := make([]bool, n.NumEdges())
	first := Edge(r.Intn(n.NumEdges()))
	owned[first] = true
	count, total := 1, n.Length(first)
	for count < maxEdges {
		var frontier []Edge
		for e := 0; e < n.NumEdges(); e++ {
			if owned[e] || total+n.Length(Edge(e)) > maxLength {
				continue
			}
			touching := false
			for _, end := range n.ends[e] {
				for _, other := range n.incident[end] {
					if owned[other] {
						touching = true
					}
				}
			}
			if touching {
				frontier = append(frontier, Edge(e))
			}
		}
		if len(frontier) == 0 {
			break
		}
		next := frontier[r.Intn(len(frontier))]
		owned[next] = true
		count++
		total += n.Length(next)
	}
	return n.Where(func(e Edge) bool { return owned[e] })
}

// TestLongestTrailCost pins what the search costs on boards the size of real
// games, so that the margin under maxTrailSteps is known rather than hoped
// for. The figures it logs (go test -v) are the ones quoted in the docs.
func TestLongestTrailCost(t *testing.T) {
	assert.For(t).ThatActual(routeMap().NumEdges()).Equals(45)
	assert.For(t).ThatActual(hexBoard().NumEdges()).Equals(72)
	assert.For(t).ThatActual(len(hexBoard().keys)).Equals(54)

	worst := func(n *Network, maxEdges, maxLength int, withBreaks bool) int {
		r := rand.New(rand.NewSource(1))
		most := 0
		for i := 0; i < 400; i++ {
			v := growOwned(n, r, maxEdges, maxLength)
			var breaks []enum.EnumKey
			if withBreaks {
				for j := 0; j < 4; j++ {
					breaks = append(breaks, n.keys[r.Intn(len(n.keys))])
				}
			}
			s := newTrailSearch(v, breaks)
			if err := s.run(); err != nil {
				t.Fatalf("holding %d (%v, breaks %v): %v", i, v.in, breaks, err)
			}
			most = max(most, s.steps)
		}
		return most
	}

	//One player's holdings: a route game gives each player 45 trains; a
	//hex game gives each 15 roads.
	routes := worst(routeMap(), 45, 45, false)
	roads := worst(hexBoard(), 15, 15, true)
	t.Logf("worst of 400 holdings: 45 trains on the route map %d steps; 15 roads on the hex board %d steps (budget %d)", routes, roads, maxTrailSteps)

	//A real holding must sit far inside the budget, not merely inside it.
	const margin = 20
	assert.For(t, "route map").ThatActual(routes*margin < maxTrailSteps).IsTrue()
	assert.For(t, "hex board").ThatActual(roads*margin < maxTrailSteps).IsTrue()

	//Every edge of a board at once is far more than one player can hold. It
	//must still finish or say it could not: never hang, never guess.
	for name, n := range map[string]*Network{"route map": routeMap(), "hex board": hexBoard()} {
		s := newTrailSearch(n.Where(all), nil)
		err := s.run()
		t.Logf("every edge of the %s: %d steps, best %d, err %v", name, s.steps, s.bestLen, err)
		if err != nil {
			assert.For(t, name).ThatActual(err).Equals(ErrTrailBudget)
		}
	}
}

func TestLongestTrailBudget(t *testing.T) {
	//A complete graph on 12 nodes with one break (so it cannot be answered
	//directly) is far beyond any board, and beyond the budget.
	const nodes = 12
	var links []Link
	for a := 0; a < nodes; a++ {
		for b := a + 1; b < nodes; b++ {
			links = append(links, link(a, b, 1+(a+b)%3))
		}
	}
	n := MustNew(nodeEnum(nodes), links)
	_, err := n.Where(all).LongestTrail(0)
	assert.For(t).ThatActual(err).Equals(ErrTrailBudget)

	//Without the break it is not walkable whole either (every node has odd
	//degree 11), so it too must give up rather than guess.
	_, err = n.Where(all).LongestTrail()
	assert.For(t).ThatActual(err).Equals(ErrTrailBudget)

	//A complete graph on 11 nodes has every degree even, so can be walked
	//whole, and is answered almost at once however dense it is: the only
	//wasted steps are single ones onto an edge that would strand the rest.
	links = nil
	total := 0
	for a := 0; a < nodes-1; a++ {
		for b := a + 1; b < nodes-1; b++ {
			links = append(links, link(a, b, 1+(a+b)%3))
			total += 1 + (a+b)%3
		}
	}
	n = MustNew(nodeEnum(nodes-1), links)
	s := newTrailSearch(n.Where(all), nil)
	assert.For(t).ThatActual(s.run()).IsNil()
	assert.For(t).ThatActual(s.result().Length).Equals(total)
	assert.For(t).ThatActual(len(s.result().Edges)).Equals(len(links))
	assert.For(t).ThatActual(s.result().Start).Equals(enum.EnumKey(0))
	assert.For(t).ThatActual(s.steps < len(links)*nodes).IsTrue()
}
