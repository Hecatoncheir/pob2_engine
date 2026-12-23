package engine

const baseTrapLimit = 7

func (f *fight) extraTraps(g *damageGroup, paid bool) int {
	if !paid || g.damage.Stats["TrapThrow"] == 0 {
		return 0
	}
	extra := int(g.bonus("ExtraTraps"))
	v := &f.gems.gifts
	if f.now < v.trapEnd {
		extra += v.trapExtra
		f.gems.add("ContingencyExtra", float64(v.trapExtra))
	}
	return extra
}

// На весь бросок расходуется одно применение. Разброс не позволяет
// считать все дополнительные ловушки гарантированными попаданиями.
func (f *fight) placeThrow(g *damageGroup, extra int) {
	for i := range 1 + extra {
		f.placeTrap(g, i >= max(1, f.hazards.trapsOnTarget))
	}
}

// Лимит общий для одновременно лежащих ловушек. Взведённые и ожидающие
// детонатора ловушки остаются в очереди в порядке броска.
func (f *fight) makeTrapRoom(g *damageGroup) {
	if g.damage.Stats["TrapThrow"] == 0 {
		return
	}
	limit := baseTrapLimit + int(g.damage.Stats["TrapLimitBonus"])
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
