/*
Package network models a map: a fixed set of links between the values of an
enum, where every link is a thing in its own right.

It is the sibling of enum/graph, and answers a different question. A
graph.Graph says whether a token may step from one space to the next: its
edges are keyed by the pair of nodes they join, so there is at most one per
pair and nothing can refer to one. A Network is an undirected multigraph whose
edges have identity: two cities may be joined by two parallel links, each with
its own length, and each can be named by a move, held in a stack and owned by
a player. Use graph for "where can this piece go"; use network for "who owns
which link, and what does that add up to". Note that graph's Connected means
"directly adjacent", which is why the path question here is called Joins.

# Three layers

A Network is static topology, built once from a table of Links and never
changed. Edge i is row i of that table.

A View is a chosen subset of a Network's edges: "the links this player owns".
It is a snapshot, holding no reference to the state or the function it was
chosen with.

Which edges go in a View is the game's business. This package imports nothing
but enum: it knows nothing of players, stacks, components or state.

# Saying who owns an edge

An Edge is a plain dense integer, so a game makes it line up with something
its state already has. Two conventions cover the usual cases.

Build a deck from the same table the Network was built from, so that a
component's DeckIndex is its Edge, and let ownership be which stack the
component sits in:

	var links = []network.Link{
		{A: cityAlder, B: cityBrook, Length: 3},
		{A: cityAlder, B: cityBrook, Length: 3}, // a parallel twin: its own Edge
		{A: cityBrook, B: cityCairn, Length: 5},
	}

	var Map = network.MustNew(cityEnum, links)

	func owned(p *playerState) *network.View {
		var edges []network.Edge
		for _, c := range p.Claimed.ImmutableComponents() {
			edges = append(edges, network.Edge(c.DeckIndex()))
		}
		return Map.Only(edges...)
	}

	done := owned(p).Joins(ticket.From, ticket.To)
	trail, err := owned(p).LongestTrail()

Or keep a sized stack with one slot per edge, so that slot i is Edge i, and
let ownership be a property of the component in the slot:

	mine := Map.Where(func(e network.Edge) bool {
		return ownerOfSlot(state, int(e)) == player
	})
	road, err := mine.LongestTrail(opponentSettlements...)

Either way the alignment is the game's promise, so check it once where the
game is set up: that the deck (or stack) has exactly Map.NumEdges() entries
and that nothing else is ever added to it. A sanitized or empty slot has no
usable index; Only panics on an edge that is out of range rather than
dropping it, so that a broken bridge is loud.

# Determinism

Games are replayed, so nothing here depends on map iteration order. Every
slice is returned in ascending order, and LongestTrail's choice among equally
long trails is a documented contract.

# Cost

Everything but LongestTrail is linear in the size of the network.
LongestTrail is exponential in the worst case: see its documentation. Call it
when scoring, or when ownership changes (storing the result in state), and
never from a move's legality check.
*/
package network

import (
	"errors"
	"fmt"

	"github.com/jkomoros/boardgame/enum"
)

// Edge identifies one link of a Network: its index in the table the Network
// was built from. Edges are dense, from 0 to NumEdges()-1.
type Edge int

// Link is one row of the table a Network is built from: the Edge is the row's
// index, the Link is what the row says. Game-specific attributes of a link
// (its colour, its cost) do not belong here; keep them in a parallel table or
// in the values of the component that stands for the link.
type Link struct {
	//A and B are the two nodes the link joins. Order carries no meaning
	//beyond being what Ends returns.
	A, B enum.EnumKey
	//Length is what the link contributes to a trail's length. 0 means 1, so a
	//table that never sets it measures trails in edges. It may not be
	//negative.
	Length int
}

// Network is an immutable, undirected multigraph whose nodes are the values
// of an enum. Get one from New. It is safe for concurrent use.
type Network struct {
	nodes enum.Enum
	//keys is the enum's values, ascending; a node's position in it is the
	//dense index used everywhere below.
	keys  []enum.EnumKey
	index map[enum.EnumKey]int
	links []Link
	//ends and lengths are per edge; ends holds dense node indexes.
	ends    [][2]int
	lengths []int
	//incident is per dense node index, each ascending by Edge.
	incident [][]Edge
}

// New returns a Network over the values of nodes, with one edge per link:
// Edge i is links[i]. Two links may join the same two nodes. It is an error
// for a link to name a node that is not in the enum, to join a node to
// itself, or to have a negative Length.
func New(nodes enum.Enum, links []Link) (*Network, error) {
	if nodes == nil {
		return nil, errors.New("network: nodes enum is nil")
	}
	keys := nodes.Values()
	n := &Network{
		nodes:    nodes,
		keys:     keys,
		index:    make(map[enum.EnumKey]int, len(keys)),
		links:    append([]Link(nil), links...),
		ends:     make([][2]int, len(links)),
		lengths:  make([]int, len(links)),
		incident: make([][]Edge, len(keys)),
	}
	for i, key := range keys {
		n.index[key] = i
	}
	for i, link := range links {
		a, ok := n.index[link.A]
		if !ok {
			return nil, fmt.Errorf("network: link %d: A (%d) is not a value of the enum", i, link.A)
		}
		b, ok := n.index[link.B]
		if !ok {
			return nil, fmt.Errorf("network: link %d: B (%d) is not a value of the enum", i, link.B)
		}
		if a == b {
			return nil, fmt.Errorf("network: link %d joins %s to itself", i, nodes.String(link.A))
		}
		if link.Length < 0 {
			return nil, fmt.Errorf("network: link %d has negative length %d", i, link.Length)
		}
		length := link.Length
		if length == 0 {
			length = 1
		}
		n.ends[i] = [2]int{a, b}
		n.lengths[i] = length
		n.incident[a] = append(n.incident[a], Edge(i))
		n.incident[b] = append(n.incident[b], Edge(i))
	}
	return n, nil
}

// MustNew is like New, but panics instead of returning an error. Useful for
// a package-level map.
func MustNew(nodes enum.Enum, links []Link) *Network {
	n, err := New(nodes, links)
	if err != nil {
		panic(err.Error())
	}
	return n
}

// NumEdges returns the number of edges. Valid edges are 0 to NumEdges()-1.
func (n *Network) NumEdges() int {
	return len(n.links)
}

// Ends returns the two nodes e joins, as its Link gave them. It panics if e
// is out of range.
func (n *Network) Ends(e Edge) (a, b enum.EnumKey) {
	n.checkEdge(e)
	return n.links[e].A, n.links[e].B
}

// Length returns the length of e, which is at least 1. It panics if e is out
// of range.
func (n *Network) Length(e Edge) int {
	n.checkEdge(e)
	return n.lengths[e]
}

// Incident returns the edges that touch node, ascending. It panics if node
// is not a value of the network's enum.
func (n *Network) Incident(node enum.EnumKey) []Edge {
	return append([]Edge(nil), n.incident[n.nodeIndex(node)]...)
}

// Parallel returns the other edges that join the same two nodes as e,
// ascending: its twins. It panics if e is out of range.
func (n *Network) Parallel(e Edge) []Edge {
	n.checkEdge(e)
	a, b := n.ends[e][0], n.ends[e][1]
	var result []Edge
	for _, other := range n.incident[a] {
		if other == e {
			continue
		}
		if n.otherEnd(other, a) == b {
			result = append(result, other)
		}
	}
	return result
}

func (n *Network) checkEdge(e Edge) {
	if e < 0 || int(e) >= len(n.links) {
		panic(fmt.Sprintf("network: edge %d out of range [0, %d)", int(e), len(n.links)))
	}
}

func (n *Network) nodeIndex(node enum.EnumKey) int {
	i, ok := n.index[node]
	if !ok {
		panic(fmt.Sprintf("network: node %d is not a value of the enum", int(node)))
	}
	return i
}

// otherEnd returns the dense index of the end of e that is not node.
func (n *Network) otherEnd(e Edge, node int) int {
	if n.ends[e][0] == node {
		return n.ends[e][1]
	}
	return n.ends[e][0]
}

// View is a subset of a Network's edges, fixed when it is made: typically
// the edges one player owns. Get one from Network.Where or Network.Only. It
// is immutable and safe for concurrent use.
type View struct {
	net *Network
	in  []bool
}

// Where returns the View of the edges for which include returns true.
// include is called exactly once per edge, in ascending order, before Where
// returns; the View keeps no reference to it or to anything it read.
func (n *Network) Where(include func(Edge) bool) *View {
	v := &View{net: n, in: make([]bool, len(n.links))}
	for i := range v.in {
		v.in[i] = include(Edge(i))
	}
	return v
}

// Only returns the View of exactly the given edges. Repeats are harmless. It
// panics if an edge is out of range.
func (n *Network) Only(edges ...Edge) *View {
	v := &View{net: n, in: make([]bool, len(n.links))}
	for _, e := range edges {
		n.checkEdge(e)
		v.in[e] = true
	}
	return v
}

// Joins reports whether a and b are linked by a path made only of the view's
// edges. A node is always joined to itself. It panics if a or b is not a
// value of the network's enum.
func (v *View) Joins(a, b enum.EnumKey) bool {
	n := v.net
	from, to := n.nodeIndex(a), n.nodeIndex(b)
	if from == to {
		return true
	}
	seen := make([]bool, len(n.keys))
	seen[from] = true
	queue := []int{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, e := range n.incident[cur] {
			if !v.in[e] {
				continue
			}
			next := n.otherEnd(e, cur)
			if seen[next] {
				continue
			}
			if next == to {
				return true
			}
			seen[next] = true
			queue = append(queue, next)
		}
	}
	return false
}
