package engine

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

func flaskBases() []baseItem {
	var result []baseItem
	bases := clientmeta.Flasks()
	for _, id := range slices.Sorted(maps.Keys(bases)) {
		category := "charms"
		if strings.Contains(id, "FourFlaskLife") {
			category = "life flasks"
		}
		if strings.Contains(id, "FourFlaskMana") {
			category = "mana flasks"
		}
		result = append(result, baseItem{Item: clientmeta.Item{ID: id}, Name: bases[id], Slots: slotHints[category]})
	}
	return result
}

var flaskRecovery = regexp.MustCompile(`^recovers ([0-9]+) (life|mana) over ([0-9]+(?:[.][0-9]+)?) seconds?$`)
var flaskCharges = regexp.MustCompile(`^consumes ([0-9]+) of ([0-9]+) charges on use$`)

var charmEffects = map[string]string{
	"grants immunity to freeze": "FreezeProtection", "used when you become frozen": "FreezeTrigger",
	"grants immunity to bleeding": "BleedProtection", "used when you start bleeding": "BleedTrigger",
	"cannot be stunned": "StunProtection", "used when you become stunned": "StunTrigger",
}

func (e *equipment) flaskProperties() {
	if !strings.HasPrefix(e.baseID, "Metadata/Items/Flasks/Four") || e.unverified {
		return
	}
	pool := ""
	if strings.Contains(e.baseID, "FlaskLife") {
		pool = "Life"
	}
	if strings.Contains(e.baseID, "FlaskMana") {
		pool = "Mana"
	}
	e.unknown = slices.DeleteFunc(e.unknown, func(v unsupportedLine) bool {
		line := strings.ToLower(v.Line)
		if pool == "" {
			if key := charmEffects[line]; key != "" {
				e.mods.Add(key, modifier.Base, 1, v.Source)
				return true
			}
			return false
		}
		if a := flaskRecovery.FindStringSubmatch(line); a != nil && strings.EqualFold(pool, a[2]) {
			return e.flaskPair(pool+"Flask", "Amount", "Seconds", a[1], a[3], v.Source)
		}
		if a := flaskCharges.FindStringSubmatch(line); a != nil {
			return e.flaskPair(pool+"Flask", "Cost", "Capacity", a[1], a[2], v.Source)
		}
		return false
	})
}
func (e *equipment) flaskPair(prefix, first, second, x, y, source string) bool {
	a, ok := parseNumber(x)
	b, valid := parseNumber(y)
	if !ok || !valid || a <= 0 || b <= 0 {
		return false
	}
	e.mods.Add(prefix+first, modifier.Base, a, source)
	e.mods.Add(prefix+second, modifier.Base, b, source)
	return true
}

// Доступное восстановление показываем отдельно. Не расходуем заряды без
// команды игрока и не превращаем срабатывание оберега в постоянный иммунитет.
func reportFlaskRecovery(r *calculation.Result, prefix string) {
	duration := r.Modifiers.Resolve(prefix+"Seconds", nil).Base
	if duration <= 0 {
		return
	}
	amount := r.Modifiers.Resolve(prefix+"Amount", nil).Apply(0, modifier.Exact)
	rate := r.Modifiers.Resolve(prefix+"Rate", nil).Apply(1, modifier.Exact)
	scale := r.Modifiers.Resolve(prefix+"Duration", nil).Apply(1, modifier.Exact)
	if rate <= 0 || scale <= 0 {
		return
	}
	duration *= scale / rate
	amount *= scale
	recovery := r.Modifiers.Resolve(prefix+"Recovery", nil)
	if prefix == "ManaFlask" && r.Modifiers.Resolve("ManaRegenFlask", nil).Known {
		recovery.Increased += r.Modifiers.Resolve("ManaRegenRate", nil).Increased
	}
	amount = max(0, recovery.Apply(amount, modifier.Exact))
	instant := 0.
	if prefix == "LifeFlask" {
		instant = min(1, r.Modifiers.Resolve("InstantLifeFlaskPct", nil).Base/100) * amount
		if instant > 0 {
			r.Stats["LifeFlaskInstant"] = instant
		}
	}
	r.Stats[prefix+"Duration"] = duration
	r.Stats[prefix+"Amount"] = amount
	r.Stats[prefix+"PerSecond"] = (amount - instant) / duration
	gain := r.Modifiers.Resolve(prefix+"Gain", nil)
	if gain.Known {
		r.Stats[prefix+"ChargesGainedPct"] = gain.Increased
	}
	if regen := r.Modifiers.Resolve(prefix+"Regen", nil); regen.Known {
		r.Stats[prefix+"ChargesPerSecond"] = gain.Apply(regen.Base, modifier.Exact)
	}
}

func reportFlasks(r *calculation.Result) {
	base := func(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
	for _, prefix := range []string{"LifeFlask", "ManaFlask"} {
		if capacity := base(prefix + "Capacity"); capacity > 0 {
			r.Stats[prefix+"Capacity"] = capacity
		}
		if cost := r.Modifiers.Resolve(prefix+"Cost", nil).Apply(0, modifier.Floor); cost > 0 {
			r.Stats[prefix+"Cost"] = cost
			uses := math.Floor(base(prefix+"Capacity") / cost)
			r.Stats[prefix+"Uses"] = uses
			chance := r.Stats["SaveFlaskCharge"]
			if chance > 0 && chance < 100 {
				r.Stats[prefix+"ExpectedUses"] = uses / (1 - chance/100)
			}
		}
		reportFlaskRecovery(r, prefix)
	}
	if base("NoCharm") > 0 {
		r.Stats["CharmSlots"] = 0
		return
	}
	if slots := base("CharmSlots"); slots > 0 {
		r.Stats["CharmSlots"] = min(3, slots)
	}
	for _, status := range []string{"Stun", "Freeze", "Bleed"} {
		if base(status+"Trigger") > 0 && base(status+"Protection") > 0 {
			r.Stats[status+"Charm"] = 1
		}
	}
}
