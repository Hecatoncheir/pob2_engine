package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"

func (f *fight) placeStandards(until float64) {
	for _, a := range f.chainState.active {
		if a.reaction == nil || a.root("cultural_standard_limit") == 0 {
			continue
		}
		a.expires = until
		a.period = a.root("base_cooldown_modifiable_repeat_interval_ms") / 1000 / max(.01, a.owner.damage.Mods.Resolve("CooldownRecovery", nil).Apply(1, modifier.Exact))
		if a.period > 0 {
			a.next = f.now + a.period
		}
		a.spawnObjects(f, a.root("base_cultural_banner_initial_spawned_object_count"))
	}
}

func (a *actionSeries) spawnObjects(f *fight, n float64) {
	v := a.reaction
	v.objects += n
	switch a.kind {
	case "wind":
		if v.contact {
			f.whirlwind(a)
			a.react(f, 0, f.now, min(a.overlap, n))
		}
	case "stoneBurst":
		v.remaining = min(a.child("base_cultural_banner_spawned_object_limit"), v.remaining+n)
	case "rune":
		if !v.contact {
			return
		}
		delay := (a.child("rune_hazard_arming_time_ms") + a.child("rune_hazard_detonate_time_ms")) / 1000
		a.react(f, 0, f.now+delay, min(a.overlap, n))
	case "pool":
		if len(a.hits) == 0 {
			return
		}
		// Пересекающиеся области одного знамени не удваивают урон цели.
		end := min(a.expires, f.seconds)
		if end > v.deadline {
			if event := f.record(a.hits[0], "trigger", 0, 0); event != nil {
				event.Duration = end - f.now
			}
		}
		a.hits[0].weight += max(0, end-max(f.now, v.deadline))
		v.deadline = end
		f.bloodGround(a)
		v.events++
	}
}

func (a *actionSeries) shatterStones(f *fight) {
	v := a.reaction
	if f.now >= a.expires || v.remaining <= 0 {
		return
	}
	f.karuiStone(a)
	a.react(f, 0, f.now, min(a.overlap, v.remaining))
	v.remaining = 0
}
