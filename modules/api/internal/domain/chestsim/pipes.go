package chestsim

import "sort"

type pos struct{ X, Y, Z int }

var neighbours = [6]pos{
	{0, 1, 0}, {0, -1, 0}, {0, 0, -1}, {0, 0, 1}, {1, 0, 0}, {-1, 0, 0},
}

func (p pos) add(d pos) pos { return pos{p.X + d.X, p.Y + d.Y, p.Z + d.Z} }

func keyOf(world string, p pos) string {
	return world + ":" + itoa(p.X) + ":" + itoa(p.Y) + ":" + itoa(p.Z)
}

func pipeKey(p Pipe) string { return keyOf(p.World, pos{p.X, p.Y, p.Z}) }

// PlanPipeMoves computes the transfers for one tick from the pipe graph and
// the container snapshots the plugin sent.
//
// Rules:
//   - a DISABLED pipe participates in nothing;
//   - an EXTRACT pipe pulls from a container adjacent to it (never the pipe
//     block itself) and pushes into the connected pipe network;
//   - an INSERT pipe delivers to a container adjacent to it;
//   - the destination must have room (empty slot or a matching stack with
//     space) in the simulated inventory; otherwise NOTHING is extracted.
//
// The simulation mutates copies of the snapshots, so two extractors cannot
// overfill the same destination in one plan. The plugin still re-checks both
// sides when applying (zero-loss guarantee if the world changed meanwhile).
func PlanPipeMoves(pipes []Pipe, snapshots []ContainerSnapshot) []PipeMove {
	if len(pipes) == 0 || len(snapshots) == 0 {
		return nil
	}
	// Group by world: pipes from another world never connect.
	byWorld := map[string][]Pipe{}
	for _, p := range pipes {
		byWorld[p.World] = append(byWorld[p.World], p)
	}

	volatile := make(map[string]*ContainerSnapshot, len(snapshots))
	for i := range snapshots {
		s := snapshots[i]
		cp := s
		cp.Slots = append([]PItem(nil), s.Slots...)
		volatile[keyOf(s.World, pos{s.X, s.Y, s.Z})] = &cp
	}

	var moves []PipeMove
	worlds := make([]string, 0, len(byWorld))
	for w := range byWorld {
		worlds = append(worlds, w)
	}
	sort.Strings(worlds)

	for _, world := range worlds {
		worldPipes := byWorld[world]
		sort.Slice(worldPipes, func(i, j int) bool {
			if worldPipes[i].X != worldPipes[j].X {
				return worldPipes[i].X < worldPipes[j].X
			}
			if worldPipes[i].Y != worldPipes[j].Y {
				return worldPipes[i].Y < worldPipes[j].Y
			}
			return worldPipes[i].Z < worldPipes[j].Z
		})

		nodes := map[string]Pipe{}
		for _, p := range worldPipes {
			if p.Mode == PipeDisabled {
				continue
			}
			nodes[pipeKey(p)] = p
		}
		if len(nodes) < 2 {
			continue
		}

		// Adjacency among active pipes.
		adj := map[string][]string{}
		for k, p := range nodes {
			base := pos{p.X, p.Y, p.Z}
			for _, d := range neighbours {
				nk := keyOf(world, base.add(d))
				if _, ok := nodes[nk]; ok {
					adj[k] = append(adj[k], nk)
				}
			}
		}

		extractors := make([]Pipe, 0)
		inserters := map[string]bool{}
		for _, p := range nodes {
			switch p.Mode {
			case PipeExtract:
				extractors = append(extractors, p)
			case PipeInsert:
				inserters[pipeKey(p)] = true
			}
		}
		sort.Slice(extractors, func(i, j int) bool {
			if extractors[i].X != extractors[j].X {
				return extractors[i].X < extractors[j].X
			}
			if extractors[i].Y != extractors[j].Y {
				return extractors[i].Y < extractors[j].Y
			}
			return extractors[i].Z < extractors[j].Z
		})
		if len(inserters) == 0 {
			continue
		}

		for _, ex := range extractors {
			ek := pipeKey(ex)
			// Containers touching this extractor.
			var sources []*ContainerSnapshot
			var dests []*ContainerSnapshot
			base := pos{ex.X, ex.Y, ex.Z}
			for _, d := range neighbours {
				n := base.add(d)
				if s, ok := volatile[keyOf(world, n)]; ok {
					// A pipe block is not a container; the plugin never sends
					// pipes in the snapshot list.
					sources = append(sources, s)
				}
			}
			if len(sources) == 0 {
				continue
			}
			// Reachable inserters via BFS over the pipe graph.
			seen := map[string]bool{ek: true}
			queue := append([]string(nil), adj[ek]...)
			reachableInserters := map[string]bool{}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				if seen[cur] {
					continue
				}
				seen[cur] = true
				if inserters[cur] {
					reachableInserters[cur] = true
				}
				for _, next := range adj[cur] {
					if !seen[next] {
						queue = append(queue, next)
					}
				}
			}
			if len(reachableInserters) == 0 {
				continue
			}

			// Collect destination containers adjacent to any reachable inserter.
			destSeen := map[string]bool{}
			for ik := range reachableInserters {
				ip := nodes[ik]
				ib := pos{ip.X, ip.Y, ip.Z}
				for _, d := range neighbours {
					n := ib.add(d)
					nk := keyOf(world, n)
					if destSeen[nk] {
						continue
					}
					if dest, ok := volatile[nk]; ok {
						destSeen[nk] = true
						dests = append(dests, dest)
					}
				}
			}
			if len(dests) == 0 {
				continue
			}
			sort.Slice(dests, func(i, j int) bool {
				if dests[i].X != dests[j].X {
					return dests[i].X < dests[j].X
				}
				if dests[i].Y != dests[j].Y {
					return dests[i].Y < dests[j].Y
				}
				return dests[i].Z < dests[j].Z
			})

			for _, src := range sources {
				si, item, count := firstStack(src.Slots)
				if si < 0 || count <= 0 {
					continue
				}
				for _, dst := range dests {
					if src == dst {
						continue
					}
					di, space := spaceFor(dst.Slots, item)
					if di < 0 || space <= 0 {
						continue
					}
					n := count
					if n > space {
						n = space
					}
					if n > 64 {
						n = 64
					}
					if n <= 0 {
						continue
					}
					// Mutate both simulated containers.
					src.Slots[si].Count -= n
					if src.Slots[si].Count <= 0 {
						src.Slots[si] = PItem{}
					}
					if dst.Slots[di].Item == "" {
						dst.Slots[di] = PItem{Item: item, Count: n}
					} else {
						dst.Slots[di].Count += n
					}
					moves = append(moves, PipeMove{
						FromWorld: src.World, FromX: src.X, FromY: src.Y, FromZ: src.Z, FromSlot: si,
						ToWorld: dst.World, ToX: dst.X, ToY: dst.Y, ToZ: dst.Z, ToSlot: di,
						Item: item, Count: n,
					})
					break
				}
			}
		}
	}
	return moves
}

func firstStack(slots []PItem) (int, string, int) {
	for i, s := range slots {
		if s.Item != "" && s.Count > 0 {
			return i, s.Item, s.Count
		}
	}
	return -1, "", 0
}

// spaceFor finds a slot that accepts item: an existing matching stack with
// room first, otherwise the first empty slot.
func spaceFor(slots []PItem, item string) (int, int) {
	for i, s := range slots {
		if s.Item == item && s.Count > 0 && s.Count < 64 {
			return i, 64 - s.Count
		}
	}
	for i, s := range slots {
		if s.Item == "" || s.Count <= 0 {
			return i, 64
		}
	}
	return -1, 0
}
