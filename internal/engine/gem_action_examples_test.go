package engine

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Независимые контрольные числа из pob2-lab. Время в файле задано
// в миллисекундах. Сами коэффициенты тест читает из снимка клиента.
type gemExample struct {
	ID       string
	Args     []json.RawMessage
	Expected []float64
}

type eventTest struct {
	*testing.T
	gemExample
	f     fight
	g     damageGroup
	v     *gemTrigger
	rite  *gemRite
	stats map[string]float64
}

func TestGemEventExamples(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/native/gem-events.json")
	if err != nil {
		t.Fatal(err)
	}
	var suite struct {
		Client, Formula string
		Level           int
		Cases           []gemExample
	}
	if err = json.Unmarshal(raw, &suite); err != nil {
		t.Fatal(err)
	}
	if suite.Formula != formulaVersion || suite.Client != LeagueVersion().Client || len(suite.Cases) != 200 {
		t.Fatal("Проверьте версию и полноту контрольных данных")
	}
	for _, input := range suite.Cases {
		t.Run(strings.Split(input.ID, "Items/")[1], func(t *testing.T) {
			c := &eventTest{T: t, gemExample: input, stats: map[string]float64{}}
			c.setup(suite.Level)
			c.verify()
		})
	}
}

func (c *eventTest) verify() {
	t, input := c.T, c.gemExample
	test := gemChecks[c.rite.id]
	if test == nil {
		t.Fatal(c.rite.id)
	}
	got := test(c)
	if len(got) != len(input.Expected) {
		t.Fatal(got)
	}
	for i, x := range got {
		if math.IsNaN(x) || math.Abs(input.Expected[i]-x) > 1e-8 {
			t.Fatalf("%s — получено %v, ожидалось %v", input.Args, got, input.Expected)
		}
	}
}

func (c *eventTest) setup(level int) {
	chain := clientmeta.Actions(c.ID)[0]
	a := chain.Root
	c.f.seconds = 120
	c.f.gems.stats = c.stats
	c.g.id = c.ID
	c.g.damage.Stats = map[string]float64{"HitChance": 100, "Speed": 1}
	c.rite = &gemRite{id: a.ID, part: a.Parts[0], level: level}
	c.v = &gemTrigger{id: a.ID, part: a.Parts[0], level: level}
	c.g.events = []*gemTrigger{c.v}
	if len(chain.Linked) > 0 {
		child, ok := linkedEventAction(chain, a.ID == nova)
		if !ok || !c.v.prepareHit(&c.g, child, level) {
			c.Fatal("Нет дочернего действия", a.ID)
		}
	}
}

func (c *eventTest) read(args ...any) {
	if len(c.Args) != len(args) {
		c.Fatal(c.Args)
	}
	for i, dst := range args {
		if err := json.Unmarshal(c.Args[i], dst); err != nil {
			c.Fatal(err)
		}
	}
}

func (c *eventTest) delay(ready float64) {
	if ready > 0 {
		c.v.hit.stock = useStock{next: ready / 1000}
	}
}

var gemChecks = map[string]func(*eventTest) []float64{
	"RainOfArrowsPlayer":  (*eventTest).rain,
	"FreezingSalvoPlayer": (*eventTest).salvo,
	"BarragePlayer":       (*eventTest).barrage,
	"WitherPlayer":        (*eventTest).wither,
	"SigilOfPowerPlayer":  (*eventTest).power,
	"SacredGroundPlayer":  (*eventTest).life,
	flareTwo:              (*eventTest).flare,
	discharge:             (*eventTest).discharge,
	malice:                (*eventTest).malice,
	staticShocks:          (*eventTest).pulses,
	currentChain:          (*eventTest).current,
	"SnipersMarkPlayer":   (*eventTest).sniper,
	"VolatileDeadPlayer":  (*eventTest).cores,
	"BoneOfferingPlayer":  (*eventTest).bone,
	"LeapSlamPlayer":      (*eventTest).leap,
	behead:                (*eventTest).behead,
	tempo:                 (*eventTest).tempo,
	stormfire:             (*eventTest).stormfire,
	nova:                  (*eventTest).nova,
	crystals:              (*eventTest).crystals,
}

func (c *eventTest) rain() []float64 {
	var now, charges float64
	c.read(&now, &charges)
	a := &attackSeries{part: c.rite.part, level: 1}
	c.f.seconds = now / 1000
	c.f.charges.pools[frenzy].current = charges
	c.f.launchRain(&c.g, a, 1)
	return []float64{float64(len(c.f.attacks)), c.f.charges.pools[frenzy].current}
}

func (c *eventTest) salvo() []float64 {
	var now float64
	var extra int
	a := &attackSeries{part: c.rite.part, level: 1}
	c.read(&now, &extra, &a.volley.fragments)
	n, fragments := a.salvo(now/1000, extra)
	return []float64{float64(1 + n), float64(fragments)}
}

func (c *eventTest) barrage() []float64 {
	var hits []float64
	var charges, base float64
	c.read(&hits, &charges, &base)
	c.f.charges.pools[frenzy].current = charges
	c.f.empowerBarrage(&damageGroup{rite: c.rite})
	c.g.id = "Metadata/Items/Gem/SkillGemFreezingSalvo"
	for _, at := range hits {
		c.f.now = at / 1000
		c.f.repeatBarrage(&c.g, 1)
	}
	return []float64{(float64(len(hits)) + c.g.weight) * base, c.stats["BarrageRepeats"]}
}

func (c *eventTest) wither() []float64 {
	var times []float64
	var now float64
	var limit int
	c.read(&times, &now, &limit)
	var w witherWindow
	for _, at := range times {
		if at <= now {
			w.apply(at/1000, c.rite.value("active_skill_withered_base_duration_ms")/1000, limit)
		}
	}
	w.advance(now / 1000)
	return []float64{float64(len(w.ends)) * c.rite.value("chaos_damage_taken_+%")}
}

func (c *eventTest) power() []float64 {
	var mana, spent, now float64
	var inside bool
	c.read(&mana, &spent, &now, &inside)
	t := &c.f.gems
	t.outside = !inside
	t.power.place(c.rite, 0, mana)
	t.spend(0, spent)
	return []float64{100 * (t.spellFactor(&c.g, now/1000) - 1)}
}

func (c *eventTest) life() []float64 {
	var mana, now float64
	var costs [][2]float64
	c.read(&mana, &costs, &now)
	p := &c.f.gems.life
	p.place(c.rite, 0, mana)
	for _, e := range costs {
		if e[0] <= now {
			p.spend(e[0]/1000, e[1])
		}
	}
	return []float64{p.bonus(now/1000, "sacred_ground_armour_evasion_energy_shield_+%_final_per_stage")}
}

func (c *eventTest) flare() []float64 {
	var before, maximum, cost, now, ready float64
	c.read(&before, &maximum, &cost, &now, &ready, &c.g.minion)
	c.delay(ready)
	c.g.damage.Stats["Mana"] = maximum
	c.f.mana.current = before - cost
	c.f.now = now / 1000
	c.v.manaFlare(&c.f, &c.g, before, cost)
	return []float64{c.f.mana.lost}
}

func (c *eventTest) discharge() []float64 {
	var hits [][2]int
	c.read(&hits)
	for _, e := range hits {
		c.f.now = float64(e[0]) / 1000
		c.f.dischargeElements(c.v, [3]bool{e[1]&1 != 0, e[1]&2 != 0, e[1]&4 != 0})
	}
	return []float64{c.stats["ElementalDischarges"], c.stats["DischargedAilments"]}
}

func (c *eventTest) malice() []float64 {
	var events [][2]int
	c.read(&events)
	for _, e := range events {
		switch e[0] {
		case 1:
			c.f.frost.until = 1
		case 2:
			c.f.useAilments(c.v, float64(e[1]))
		case 3:
			c.f.consumeFreeze()
		}
	}
	return []float64{c.stats["MaliceApplications"], c.stats["MaliceBaseDamage"]}
}

func (c *eventTest) pulses() []float64 {
	var elapsed float64
	c.read(&elapsed, &c.f.gems.nearby)
	c.f.gems.openPulses(c.v, 0)
	c.f.gems.emit(c.v, elapsed/1000)
	return []float64{c.stats["StaticShockNearbyHits"]}
}

func (c *eventTest) current() []float64 {
	var shocked, electrocuted bool
	var targets []bool
	c.read(&shocked, &electrocuted, &targets)
	for _, wet := range targets {
		if wet {
			c.f.gems.wet++
		}
	}
	c.f.fireElectricEvents(&c.g, shocked, electrocuted, 1)
	return []float64{c.stats["DeadlyCurrentNearbyHits"]}
}

func (c *eventTest) sniper() []float64 {
	var start, charges float64
	var events [][2]float64
	c.read(&start, &events, &charges)
	c.f.charges.pools[frenzy].limit = 100
	c.f.gems.mark = sniperMark{until: (start + c.rite.value("base_skill_effect_duration")) / 1000, charges: charges}
	for _, e := range events {
		if e[0] < start {
			continue
		}
		c.f.now = e[0] / 1000
		c.g.damage.Stats["CritChance"] = 100 * e[1]
		c.f.sniperFactor(&c.g)
		if c.stats["SniperMarkActivations"] > 0 {
			return []float64{e[0], c.f.charges.pools[frenzy].current}
		}
	}
	return []float64{-1, 0}
}

func (c *eventTest) cores() []float64 {
	var times []float64
	var end float64
	c.read(&c.f.gems.corpses, &times, &end)
	c.g.damage.Stats["CoreSeconds"] = c.rite.value("base_skill_effect_duration") / 1000
	c.g.damage.Stats["CoreCorpses"] = c.rite.value("volatile_dead_base_number_of_corpses_to_consume")
	for _, at := range times {
		if at <= end {
			c.f.now = at / 1000
			c.f.createCore(&c.g)
		}
	}
	c.f.now = end / 1000
	c.f.releaseAttacks(false)
	return []float64{c.stats["VolatileExplosions"], float64(len(c.f.attacks))}
}

func (c *eventTest) bone() []float64 {
	b := &c.f.gems.shield
	var hits []float64
	c.read(&b.life, &hits)
	b.place(c.rite, 0)
	total, index := 0.0, -1.0
	for i, hit := range hits {
		damage, absorbed := b.receive(0, hit)
		total += damage
		if absorbed {
			index = float64(i)
		}
	}
	return []float64{total, index}
}

func (c *eventTest) leap() []float64 {
	var main, off float64
	var dual bool
	c.read(&main, &off, &dual)
	if !dual {
		return []float64{main}
	}
	r := calculation.Result{}
	g := build.Gem{ID: c.ID, Level: 1}
	w := pairedStrike(weaponStats{Min: main, Speed: 1}, weaponStats{Min: off, Speed: 1}, &r, "test", g)
	return []float64{r.Modifiers.Resolve("Damage", modifier.Scope{"attack": true}).Apply(w.Min, modifier.Exact)}
}

func (c *eventTest) behead() []float64 {
	var now float64
	var kills []float64
	c.read(&kills, &now)
	total := 0.0
	for _, at := range kills {
		// Один источник на каждое событие. Следующее убийство этим
		// источником гарантированно приходится за пределы примера.
		c.v.rareFirst = 1 + at/1000
		c.v.rareRate = 1 / (1 + now/1000)
		total += c.v.stealCount(1 + now/1000)
	}
	return []float64{total}
}

func (c *eventTest) tempo() []float64 {
	var uses []bool
	c.read(&c.v.phase, &uses)
	for _, valid := range uses {
		if valid {
			c.v.payEvent(&c.f)
		}
	}
	return []float64{c.stats["TempoHobbleUses"], c.stats["TempoCriticalUses"], c.stats["TempoDamageUses"]}
}

func (c *eventTest) stormfire() []float64 {
	var ignite float64
	var source, skill int
	c.read(&ignite, &source, &skill)
	c.f.seconds = 1
	c.g.index = skill
	origin := &damageGroup{index: source}
	if source == skill {
		origin = &c.g
	}
	c.f.fireElectricEvents(origin, true, false, 1)
	return []float64{c.g.stormfireDamage(ignite, 1)}
}

func (c *eventTest) nova() []float64 {
	var life, count float64
	var hits []float64
	c.read(&life, &hits)
	for _, at := range hits {
		cost := c.v.novaCost(at/1000, life, 0)
		if cost > 0 {
			life -= cost
			count++
		}
	}
	return []float64{life, count}
}

func (c *eventTest) crystals() []float64 {
	var n int
	var now, ready float64
	c.read(&c.v.bleeding, &c.g.damage.Target.Aggravated, &n, &now, &ready)
	c.delay(ready)
	for range n {
		c.v.expiry = append(c.v.expiry, math.Inf(1))
	}
	c.f.now = now / 1000
	c.f.triggerBlood(c.v, &c.g)
	return []float64{c.stats["HaemocrystalsCreated"], c.stats["HaemocrystalsBleedsConsumed"]}
}
