package network

import (
	"errors"

	"github.com/jkomoros/boardgame/enum"
)

// Trail is a walk along edges that uses no edge twice. It may visit a node
// more than once.
type Trail struct {
	//Start is the node the trail sets out from. It is meaningful only when
	//the trail has edges.
	Start enum.EnumKey
	//Edges are the edges walked, in order.
	Edges []Edge
	//Length is the sum of the edges' lengths: the number of edges, in a
	//network whose links never set Length.
	Length int
}

// ErrTrailBudget is returned by View.LongestTrail when the search is cut off
// before it can be sure of the answer.
var ErrTrailBudget = errors.New("network: longest trail search exceeded its step budget")

// maxTrailSteps bounds the edges one LongestTrail call may walk. The step
// count depends only on the view and the breaks, so a call either always
// fits or never does: see TestLongestTrailCost for what real boards cost.
const maxTrailSteps = 1 << 21

// LongestTrail returns the longest trail that can be walked along the view's
// edges: the longest walk that uses no edge twice, measured by the sum of its
// edges' lengths. Nodes may be revisited.
//
// A trail may start or end at a node in breaks, but may not pass through
// one: that is how an opponent's piece on a node cuts a road in two. It
// panics if a break is not a value of the network's enum.
//
// Among the trails of the greatest length, the one returned is the first in
// order of Start, then of Edges compared element by element. That choice is
// a contract, so the result is safe to store in state. A view with no edges
// gives the zero Trail.
//
// Finding the longest trail is exponential in the worst case. The search
// prunes hard, and answers directly for a connected group of edges that can
// be walked in one go (one with no more than two nodes of odd degree and no
// breaks), so the boards and piece limits of real games cost little: the
// worst of 400 random 45-train holdings on a 45-link route map took about
// 15,000 steps, and of 15-road holdings on a 72-edge hex board about 200,
// against a budget of two million. Should a call need more than that budget
// it returns ErrTrailBudget rather than an answer that might be wrong; that
// takes a view far denser than one player can hold, such as every link of
// the route map at once. Call it when scoring or when ownership changes, not
// from a legality check.
func (v *View) LongestTrail(breaks ...enum.EnumKey) (Trail, error) {
	s := newTrailSearch(v, breaks)
	err := s.run()
	return s.result(), err
}

// trailSearch is one depth-first search for the longest trail. It visits
// trails in exactly the order of the tie-break contract (start ascending,
// then edges ascending, a prefix before its extensions) and replaces its
// best only with a strictly longer trail, so the best it ends with is the
// first of the longest. Pruning must therefore only ever discard a branch
// that cannot hold a trail strictly longer than the best so far.
type trailSearch struct {
	net     *Network
	in      []bool
	isBreak []bool

	//noPrune turns off every bound, leaving the plain exhaustive search, so
	//that tests can check pruning changes nothing.
	noPrune bool

	used  []bool
	path  []Edge
	start int
	steps int

	//target, when non-zero, is a length some trail from the current start's
	//component is known to reach, so branches that cannot reach it are dead.
	target int

	found     bool
	bestStart int
	bestEdges []Edge
	bestLen   int

	//scratch for bound.
	nodeStamp []int
	edgeStamp []int
	degree    []int
	stamp     int
	queue     []int
	touched   []int
}

func newTrailSearch(v *View, breaks []enum.EnumKey) *trailSearch {
	n := v.net
	s := &trailSearch{
		net:       n,
		in:        v.in,
		isBreak:   make([]bool, len(n.keys)),
		used:      make([]bool, len(n.links)),
		nodeStamp: make([]int, len(n.keys)),
		edgeStamp: make([]int, len(n.links)),
		degree:    make([]int, len(n.keys)),
	}
	for _, b := range breaks {
		s.isBreak[n.nodeIndex(b)] = true
	}
	return s
}

func (s *trailSearch) result() Trail {
	if !s.found {
		return Trail{}
	}
	return Trail{
		Start:  s.net.keys[s.bestStart],
		Edges:  append([]Edge(nil), s.bestEdges...),
		Length: s.bestLen,
	}
}

func (s *trailSearch) run() error {
	targets := s.componentTargets()
	for node := range s.net.keys {
		s.start = node
		s.target = targets[node]
		if err := s.walk(node, 0); err != nil {
			return err
		}
	}
	return nil
}

// componentTargets returns, per node, the length a trail in that node's
// connected group of view edges is known to reach, or 0 if nothing is known.
// A group with no break in it and at most two nodes of odd degree can be
// walked whole (it has an Euler trail), so its target is its total length.
func (s *trailSearch) componentTargets() []int {
	n := s.net
	targets := make([]int, len(n.keys))
	if s.noPrune {
		return targets
	}
	seen := make([]bool, len(n.keys))
	for root := range n.keys {
		if seen[root] {
			continue
		}
		seen[root] = true
		members := []int{root}
		total, odd, hasBreak := 0, 0, false
		for i := 0; i < len(members); i++ {
			cur := members[i]
			degree := 0
			for _, e := range n.incident[cur] {
				if !s.in[e] {
					continue
				}
				degree++
				//Each edge is met from both ends; halve the total below.
				total += n.lengths[e]
				next := n.otherEnd(e, cur)
				if !seen[next] {
					seen[next] = true
					members = append(members, next)
				}
			}
			if degree%2 == 1 {
				odd++
			}
			if s.isBreak[cur] {
				hasBreak = true
			}
		}
		if hasBreak || odd > 2 {
			continue
		}
		for _, member := range members {
			targets[member] = total / 2
		}
	}
	return targets
}

// walk extends the current trail, which has reached cur with the given
// length, in every way.
func (s *trailSearch) walk(cur int, length int) error {
	if length > s.bestLen {
		s.found = true
		s.bestLen = length
		s.bestStart = s.start
		s.bestEdges = append(s.bestEdges[:0], s.path...)
	}
	if len(s.path) > 0 && s.isBreak[cur] {
		//Arrived at a break: the trail may end here but not go on.
		return nil
	}
	if !s.noPrune {
		bound := length + s.bound(cur)
		if bound <= s.bestLen || bound < s.target {
			return nil
		}
	}
	n := s.net
	for _, e := range n.incident[cur] {
		if !s.in[e] || s.used[e] {
			continue
		}
		s.steps++
		if s.steps > maxTrailSteps {
			return ErrTrailBudget
		}
		s.used[e] = true
		s.path = append(s.path, e)
		err := s.walk(n.otherEnd(e, cur), length+n.lengths[e])
		s.path = s.path[:len(s.path)-1]
		s.used[e] = false
		if err != nil {
			return err
		}
	}
	return nil
}

// bound returns an upper limit on the length any trail can add by carrying on
// from cur over edges not yet used.
//
// It gathers the unused edges still reachable from cur (not looking past a
// break, which no trail can cross) and sums them. Then it takes off what
// parity says must be left behind: a single trail can put right only two
// nodes of odd degree, its own two ends, so with k odd nodes among those
// edges at least (k-2)/2 of them go unwalked, or k/2 if cur itself is even.
func (s *trailSearch) bound(cur int) int {
	n := s.net
	s.stamp++
	s.queue = append(s.queue[:0], cur)
	s.touched = s.touched[:0]
	s.visit(cur)
	sum, shortest := 0, 0
	for i := 0; i < len(s.queue); i++ {
		node := s.queue[i]
		for _, e := range n.incident[node] {
			if !s.in[e] || s.used[e] || s.edgeStamp[e] == s.stamp {
				continue
			}
			s.edgeStamp[e] = s.stamp
			length := n.lengths[e]
			sum += length
			if shortest == 0 || length < shortest {
				shortest = length
			}
			next := n.otherEnd(e, node)
			fresh := s.visit(next)
			s.degree[node]++
			s.degree[next]++
			if fresh && !s.isBreak[next] {
				s.queue = append(s.queue, next)
			}
		}
	}
	odd := 0
	for _, node := range s.touched {
		if s.degree[node]%2 == 1 {
			odd++
		}
	}
	if odd == 0 {
		return sum
	}
	unwalked := odd / 2
	if s.degree[cur]%2 == 1 {
		unwalked--
	}
	return sum - unwalked*shortest
}

// visit marks node as seen in the current bound pass, resetting its degree,
// and reports whether it was new.
func (s *trailSearch) visit(node int) bool {
	if s.nodeStamp[node] == s.stamp {
		return false
	}
	s.nodeStamp[node] = s.stamp
	s.degree[node] = 0
	s.touched = append(s.touched, node)
	return true
}
