package engine

func (f *fight) extraTraps(g *damageGroup, paid bool) int {
	v := &f.gems.gifts
	if !paid || f.now >= v.trapEnd || g.damage.Stats["TrapThrow"] == 0 {
		return 0
	}
	stock := &g.link.useStock
	count := 0
	for count < v.trapExtra && f.stockReady(stock, g.damage.Stats) {
		f.useOrdnance(stock, g.damage.Stats)
		count++
	}
	f.gems.add("ContingencyExtra", float64(count))
	return count
}

// Лимит общий для одновременно лежащих ловушек. Взведённые и ожидающие
// детонатора ловушки остаются в очереди в порядке броска.
func (f *fight) makeTrapRoom(g *damageGroup) {
	if g.damage.Stats["TrapThrow"] == 0 {
		return
	}
	limit := 5 + int(g.damage.Stats["TrapLimitBonus"])
	if f.now < f.gems.gifts.trapEnd {
		limit += f.gems.gifts.trapLimit
	}
	pending := f.hazards.pending
	count := 0
	for _, trap := range pending {
		if trap.group.damage.Stats["TrapThrow"] > 0 {
			count++
		}
	}
	if count < max(1, limit) {
		return
	}
	for i, trap := range pending {
		if trap.group.damage.Stats["TrapThrow"] > 0 {
			f.hazards.pending = append(pending[:i], pending[i+1:]...)
			f.gems.add("TrapsReplaced", 1)
			return
		}
	}
}

func (f *fight) scheduleCluster(g *damageGroup, h linkedHit, weight float64) {
	s := g.damage.Stats
	n := int(min(f.hazards.secondaryHits, s["SecondaryCount"]))
	for i := range n {
		delay := s["ClusterFirst"] + (float64(i)+.5)*(s["ClusterLast"]-s["ClusterFirst"])/float64(n)
		f.hazards.delayed = append(f.hazards.delayed, delayedAction{at: f.now + delay, group: g, hit: h, weight: weight})
	}
	f.sortDelayed()
}

func (f *fight) detonateCluster() {
	changed := false
	for i := range f.hazards.delayed {
		e := &f.hazards.delayed[i]
		if e.fragment == nil && e.group.damage.Stats["ClusterLast"] > 0 && e.at > f.now {
			e.at = f.now
			e.hit.detonated = true
			changed = true
			f.gems.add("ClusterDetonated", 1)
		}
	}
	if changed {
		f.sortDelayed()
		f.processDelayed()
	}
}
