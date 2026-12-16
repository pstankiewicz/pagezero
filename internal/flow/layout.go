package flow

import "sort"

// DefaultLimit is how many routines a layout shows before "N more".
const DefaultLimit = 400

// Layout is a layered placement of the first routines of a graph: columns
// (layers) from the entry points to the right, rows inside a column.
type Layout struct {
	// Nodes lists the shown routines in reading order: column by column, top
	// to bottom.
	Nodes []int
	// Layer and Row are indexed by node ID; Layer is -1 for a hidden node.
	Layer, Row []int
	Layers     int
	Rows       int // rows of the tallest column
	// Hidden is how many routines the limit left out.
	Hidden int
	// Edges lists the indexes of the edges with both ends shown.
	Edges []int
	// Back marks (by edge index) the edges that point backwards (a cycle) or
	// stay in a column; they are drawn from the right side of the source to
	// the left side of the target all the same.
	Back map[int]bool
}

// Layout places the first limit routines of the graph (in Order). It deterministic:
// the same graph gives the same layout. Layering is the longest path over the
// edges once the edges that close a cycle are left out; the rows of a column
// are ordered by the mean row of the neighbours, four sweeps.
func (g *Graph) Layout(limit int) *Layout {
	n := len(g.Nodes)
	if limit <= 0 || limit > n {
		limit = n
	}
	l := &Layout{Layer: make([]int, n), Row: make([]int, n), Back: map[int]bool{}}
	for i := range l.Layer {
		l.Layer[i], l.Row[i] = -1, 0
	}
	shown := make([]bool, n)
	for _, id := range g.Order[:limit] {
		shown[id] = true
	}
	l.Hidden = n - limit
	for i := range g.Edges {
		if e := &g.Edges[i]; shown[e.From] && shown[e.To] {
			l.Edges = append(l.Edges, i)
		}
	}
	// Edges that close a cycle: an iterative depth first search in Order.
	const (
		white = iota
		grey
		black
	)
	state := make([]uint8, n)
	type frame struct{ node, next int }
	var post []int
	for _, root := range g.Order[:limit] {
		if state[root] != white {
			continue
		}
		stack := []frame{{root, 0}}
		state[root] = grey
		for len(stack) > 0 {
			f := &stack[len(stack)-1]
			if f.next >= len(g.Out[f.node]) {
				state[f.node] = black
				post = append(post, f.node)
				stack = stack[:len(stack)-1]
				continue
			}
			ei := g.Out[f.node][f.next]
			f.next++
			e := &g.Edges[ei]
			if !shown[e.To] {
				continue
			}
			switch state[e.To] {
			case grey:
				l.Back[ei] = true
			case white:
				state[e.To] = grey
				stack = append(stack, frame{e.To, 0})
			}
		}
	}
	// Longest path layering in topological order (reverse post order).
	layer := make([]int, n)
	for i := len(post) - 1; i >= 0; i-- {
		u := post[i]
		for _, ei := range g.Out[u] {
			e := &g.Edges[ei]
			if !shown[e.To] || l.Back[ei] || e.To == u {
				if e.To == u {
					l.Back[ei] = true
				}
				continue
			}
			if layer[u]+1 > layer[e.To] {
				layer[e.To] = layer[u] + 1
			}
		}
	}
	for _, id := range g.Order[:limit] {
		l.Layer[id] = layer[id]
		l.Layers = max(l.Layers, layer[id]+1)
	}
	cols := make([][]int, l.Layers)
	for _, id := range g.Order[:limit] {
		cols[layer[id]] = append(cols[layer[id]], id)
	}
	// setRows records the rows of one column; a sweep touches each column
	// once, so it stays linear in the nodes.
	setRows := func(c []int) {
		for r, id := range c {
			l.Row[id] = r
		}
	}
	for _, c := range cols {
		setRows(c)
	}
	// Barycentre sweeps.
	bary := func(id int, in bool) (float64, bool) {
		sum, k := 0.0, 0
		list := g.Out[id]
		if in {
			list = g.In[id]
		}
		for _, ei := range list {
			if l.Back[ei] {
				continue
			}
			o := g.Edges[ei].To
			if in {
				o = g.Edges[ei].From
			}
			if !shown[o] {
				continue
			}
			sum += float64(l.Row[o])
			k++
		}
		if k == 0 {
			return 0, false
		}
		return sum / float64(k), true
	}
	sortCol := func(c []int, in bool) {
		key := make(map[int]float64, len(c))
		for r, id := range c {
			if b, ok := bary(id, in); ok {
				key[id] = b
			} else {
				key[id] = float64(r)
			}
		}
		sort.SliceStable(c, func(a, b int) bool { return key[c[a]] < key[c[b]] })
	}
	for round := 0; round < 4; round++ {
		for i := 1; i < len(cols); i++ {
			sortCol(cols[i], true)
			setRows(cols[i])
		}
		for i := len(cols) - 2; i >= 0; i-- {
			sortCol(cols[i], false)
			setRows(cols[i])
		}
	}
	for _, c := range cols {
		l.Rows = max(l.Rows, len(c))
		l.Nodes = append(l.Nodes, c...)
	}
	return l
}

// Shown reports whether the layout shows the node.
func (l *Layout) Shown(id int) bool { return id >= 0 && id < len(l.Layer) && l.Layer[id] >= 0 }

// LimitFor returns the limit that shows the node (a multiple of step above
// current when it is hidden).
func (g *Graph) LimitFor(id, current, step int) int {
	if id < 0 || id >= len(g.Rank) || g.Rank[id] < current {
		return current
	}
	need := g.Rank[id] + 1
	return (need + step - 1) / step * step
}
