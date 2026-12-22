package engine

type wallEvent struct {
	group      *damageGroup
	at, factor float64
}

func wallSlamBonus(g *damageGroup) float64 {
	return (g.series.part.Stats["shield_wall_damage_+%_final_when_slammed"] + g.damage.Stats["WallSlamMore"]) / 100
}

func (f *fight) placeWall(g *damageGroup, factor float64) {
	a := g.series
	rule := a.part.Stats
	if a.slam {
		f.wallHit(g, factor*(1+wallSlamBonus(g)))
		return
	}
	limit := int(rule["base_number_of_shield_walls_allowed"])
	if len(f.walls) >= limit && len(f.walls) > 0 {
		f.breakFirst(false)
	}
	delay := min(a.wallDelay, rule["base_skill_effect_duration"]/1000)
	f.walls = append(f.walls, wallEvent{g, f.now + delay, factor})
	f.expireWalls()
}
func (f *fight) expireWalls() {
	for len(f.walls) > 0 && f.walls[0].at <= f.now+1e-9 {
		wall := f.walls[0]
		if wall.group.series.wallDelay < .5 {
			penalty := wall.group.series.part.Stats["shield_wall_damage_+%_final_for_first_500_ms_when_not_killed_by_self"]
			f.walls[0].factor *= 1 + penalty/100
		}
		f.breakFirst(false)
	}
}

func (f *fight) breakFirst(slam bool) {
	wall := f.walls[0]
	f.walls = f.walls[1:]
	if slam {
		wall.factor *= 1 + wallSlamBonus(wall.group)
	}
	f.wallHit(wall.group, wall.factor)
}

func (f *fight) wallHit(g *damageGroup, factor float64) {
	for range int(g.series.segments) {
		f.strikeOnce(g, factor)
	}
	g.series.secondaryHits += g.series.segments
}

func (a *attackSeries) clearSpikes(now float64) {
	for len(a.spikes) > 0 && a.spikes[0] <= now+1e-9 {
		a.spikes = a.spikes[1:]
	}
}
func (a *attackSeries) placeSpike(f *fight, g *damageGroup) {
	a.clearSpikes(f.now)
	limit := int(a.part.Values[a.level]["spike_slam_max_spikes"])
	if len(a.spikes) >= limit && len(a.spikes) > 0 {
		a.spikes = a.spikes[1:]
	}
	a.spikes = append(a.spikes, f.now+a.part.Stats["base_skill_effect_duration"]/1000)
	if a.spikeEvery > 0 && int(g.uses)%a.spikeEvery == 0 {
		f.breakSpikes(g)
	}
}

func (f *fight) breakSpikes(g *damageGroup) {
	a := g.series
	a.clearSpikes(f.now)
	factor := a.ratio * (1 + float64(len(a.spikes))*g.damage.Stats["SpikeMorePerSpike"]/100)
	for range a.spikes {
		f.extraStrike(g, factor)
		a.secondaryHits++
	}
	a.spikes = nil
}

func (f *fight) breakObjects(g *damageGroup) {
	if g.charge.Kind == "warcry" {
		for _, spikes := range f.spikeGroups {
			f.breakSpikes(spikes)
		}
		for len(f.walls) > 0 {
			f.breakFirst(false)
		}
		return
	}
	if len(f.walls) == 0 || g.series == nil {
		return
	}
	if g.series.id == "RollingSlamFirstSlamPlayer" || g.series.id == "RollingSlamSecondSlamPlayer" || g.series.id == "VaultingImpactPlayer" || g.series.id == "EarthshatterPlayer" {
		for len(f.walls) > 0 {
			f.breakFirst(true)
		}
	}
}
