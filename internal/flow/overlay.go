package flow

// Measure is what a profiler or raster timeline run measured for one routine.
type Measure struct {
	Name string
	Addr int
	// First and Last are the first and last raster line the routine ran on.
	First, Last int
	// Cycles is the cycles per frame.
	Cycles float64
}

// Overlay attaches measured runs to the nodes: a measure belongs to the node
// with its address, else to the one with its name. Earlier results are
// cleared. It returns how many nodes got one.
func (g *Graph) Overlay(ms []Measure) int {
	for i := range g.Nodes {
		g.Nodes[i].Meas = nil
	}
	byAddr := map[int]int{}
	byName := map[string]int{}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if n.Roles&RoleExternal != 0 {
			continue
		}
		byAddr[n.Addr] = i
		if _, ok := byName[n.Name]; !ok {
			byName[n.Name] = i
		}
	}
	hit := 0
	for k := range ms {
		m := &ms[k]
		id, ok := byAddr[m.Addr]
		if !ok {
			if id, ok = byName[m.Name]; !ok {
				continue
			}
		}
		if g.Nodes[id].Meas == nil {
			hit++
		}
		g.Nodes[id].Meas = m
	}
	return hit
}
