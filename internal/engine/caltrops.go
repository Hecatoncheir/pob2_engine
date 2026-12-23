package engine

import (
	"math"
	"slices"
)

// В character.ot у героя maximum_caltrops_allowed = 20.
// Шип занимает место с момента падения до контакта или истечения срока.
// Броски от переката и перемещения могут чередоваться.
type caltropField struct {
	drops, active []float64
	limit         int
}

func (a *actionSeries) prepareCaltrops() {
	if a.kind != "caltrops" {
		return
	}
	a.field.limit = max(1, 20+int(math.Floor(a.child("maximum_caltrops_allowed"))))
	a.owner.damage.Stats["CaltropLimit"] = float64(a.field.limit)
}

func (c *caltropField) boundary(at float64) float64 {
	if len(c.drops) > 0 {
		at = min(at, c.drops[0])
	}
	if len(c.active) > 0 {
		at = min(at, c.active[0])
	}
	return at
}

func (a *actionSeries) advanceCaltrops(f *fight) {
	c := &a.field
	// В один момент старые шипы сначала освобождают место новым.
	for len(c.active) > 0 && c.active[0] <= f.now+timeEpsilon {
		c.active = c.active[1:]
		a.resolveCaltrop(f)
	}
	for len(c.drops) > 0 && c.drops[0] <= f.now+timeEpsilon {
		a.placeCaltrop(f, c.drops[0])
		c.drops = c.drops[1:]
	}
}

func (a *actionSeries) placeCaltrop(f *fight, at float64) {
	c := &a.field
	f.gems.add("CaltropsPlaced", 1)
	if len(c.active) >= c.limit {
		c.active = c.active[1:]
		f.gems.add("CaltropsReplaced", 1)
	}
	end := at + min(a.duration, a.contact)
	if end <= f.now+timeEpsilon {
		a.resolveCaltrop(f)
		return
	}
	c.active = append(c.active, end)
	if s := f.gems.stats; s != nil {
		s["CaltropsPeak"] = max(s["CaltropsPeak"], float64(len(c.active)))
	}
}

func (a *actionSeries) resolveCaltrop(f *fight) {
	if a.contact+timeEpsilon >= a.duration {
		f.gems.add("CaltropsExpired", 1)
		return
	}
	f.gems.add("CaltropsActivated", 1)
	a.attack(f, 0, f.now, 1)
}

func (a *actionSeries) scatter(f *fight, travel bool) {
	count := a.root("skill_buff_grants_caltrops_on_dodge_X_triggers")
	start := a.root("skill_buff_grants_caltrops_on_dodge_first_trigger_at_%_dodge") / 100
	interval := a.root("skill_buff_grants_caltrops_on_dodge_trigger_interval_%_dodge") / 100
	if travel {
		count = a.root("skill_buff_grants_caltrops_on_travel_skill_X_triggers")
		start, interval = 0, 0
	}
	a.owner.uses++
	for i := range int(count) {
		at := f.now + (start+interval*float64(i))*a.rollTime
		a.field.drops = append(a.field.drops, at)
	}
	slices.Sort(a.field.drops)
	a.advanceCaltrops(f)
}
