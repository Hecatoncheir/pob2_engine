package engine

import (
	"math"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func earlyPassives(m build.Model) modifier.List {
	nodes, _ := activeNodes(m)
	return native.EarlyPassives(m.Class, m.AscendancyID, nodes)
}

func clientItem(mods, early modifier.List, slot string) {
	if slot != "Amulet" && !strings.HasPrefix(slot, "Ring ") {
		return
	}
	scale := 1 + early.Resolve("JewelleryBonus", nil).Base/100
	transfer := slot == "Amulet" && early.Resolve("MinionAmulet", nil).Known
	if !transfer && scale == 1 {
		return
	}
	for i, m := range mods {
		if m.Kind != modifier.Base && m.Kind != modifier.Increase {
			continue
		}
		if transfer {
			mods[i].Stat = "Minion" + m.Stat
		}
		mods[i].Value = math.Trunc(m.Value*scale*100) / 100
	}
}

// Преобразуем только исходные диапазоны. Новые части не должны снова
// участвовать в том же преобразовании на следующей итерации.
func convertClientDamage(mods modifier.List) {
	fire := mods.Resolve("AvatarOfFire", nil).Known
	chaos := mods.Resolve("FireSpellChaos", nil).Known
	spectral := mods.Resolve("SpectralConversion", nil).Known
	if !fire && !chaos && !spectral {
		return
	}
	for i, m := range mods {
		key, element, ok := strings.Cut(m.Stat, ".")
		if !ok || m.Kind != modifier.Base || key != "DamageMin" && key != "DamageMax" {
			continue
		}
		if spectral && element == "physical" {
			element = "chaos"
		}
		if chaos && element == "fire" {
			element = "chaos"
		}
		if fire && element != "fire" {
			element = "fire"
			mods[i].Value *= .75
		}
		mods[i].Stat = key + "." + element
	}
}

type combatMods struct {
	*calculation.Result
}

func (r combatMods) base(key string) float64 { return r.Modifiers.Resolve(key, nil).Base }
func (r combatMods) add(key, kind string, v float64) {
	if v != 0 {
		r.Modifiers.Add(key, kind, v, "tree.combat")
	}
}

func clientCombat(m build.Model, r *calculation.Result, flags native.Conditions) {
	mods := combatMods{r}
	mods.buffs(m, flags)
	mods.hits(m, flags)
	mods.resources(m, flags)
	mods.skillTypes(flags)
	mods.otherEffects(m, flags)
}

func (r combatMods) buffs(m build.Model, flags native.Conditions) {
	base, add := r.base, r.add
	if base("Gigantic") > 0 {
		add("MinionDamage", modifier.More, 20)
		add("MinionLife", modifier.More, 20)
	}
	if base("SurgePerMissing") > 0 {
		// Размер маны известен после подсчёта ресурсов.
		r.Stats["SurgePerMissing"] = base("SurgePerMissing")
	}
	if base("HauntByShade") > 0 && m.Config["shadeDistance"].Value != "" && configured(m, "shadeDistance", 0) <= 2 {
		add("Haunted", modifier.Base, 1)
	}
	if base("CryDebilitate") > 0 && flags["warcryActive"] {
		add("DamageTaken", modifier.Increase, -10)
	}
	if flags["markedConsumed"] {
		add("CritChance", modifier.Base, min(10, base("MarkWeakness")))
	}
	if flags["nearBanner"] {
		for _, element := range []string{"Fire", "Lightning", "Cold"} {
			add(element+"Resist", modifier.Base, base("BannerElementalResist"))
		}
	}
}

func (r combatMods) hits(m build.Model, flags native.Conditions) {
	base, add, mods := r.base, r.add, &r.Modifiers
	if flags["attackSkill"] {
		flat := math.Floor(base("PhysicalPerAccuracy") * base("WeaponAccuracy") / 100)
		for _, side := range []string{"Min", "Max"} {
			add("Damage"+side+".physical", modifier.Base, flat)
			if flags["usesThrownWeapon"] {
				for _, el := range []string{"Fire", "Lightning", "Cold"} {
					add("Damage"+side+"."+strings.ToLower(el), modifier.Base, base("Thrown"+el)*configured(m, "thrown"+el, 0)/100)
				}
			}
		}
	}
	if flags["intimidated"] && base("IntimidateChance") > 0 {
		pct := mods.Resolve("IntimidateEffect", nil).Apply(10, modifier.Exact)
		add("TargetTaken", modifier.Base, pct)
		add("DamageTaken", modifier.Increase, -pct)
	}
	if flags["enemyPinned"] {
		add("DamageTaken", modifier.Increase, mods.Resolve("PinnedEnemyDamage", nil).Increased)
	}
	if base("RollReduction") > 0 {
		add("DamageTaken", modifier.More, -30)
	}
	if base("LowLifeRevenge") > 0 && flags["hitOnLow"] {
		add("Damage", modifier.More, 20)
	}
	if base("ElectrocuteShock") > 0 && flags["enemyElectrocuted"] {
		r.Stats["ElectrocutedTarget"] = 1
	}
	if base("EntryWither") > 0 && flags["justEntered"] {
		add("EntryWitherStack", modifier.Base, 1)
	}
	if base("StormPlant") > 0 && flags["spellSkill"] && (flags["stormSkill"] || flags["plantSkill"]) {
		add("Damage", modifier.More, 50)
		add("SkillCost", modifier.More, -50)
		add("SkillDuration", modifier.More, -75)
	}
}

func (r combatMods) resources(m build.Model, flags native.Conditions) {
	base, add := r.base, r.add
	if base("EldritchBattery") > 0 {
		add("ManaCost", modifier.More, 100)
	}
	if base("VaalPact") > 0 {
		add("LifeLeechAmount", modifier.More, 50)
		add("LifeLeechSpeed", modifier.More, -67)
		add("RetainLifeLeech", modifier.Base, 1)
		add("LifeFlaskRecovery", modifier.More, -100)
	}
	if base("LifeRecharge") > 0 {
		add("LifeFlaskRecovery", modifier.More, -50)
	}
	if base("NoCharm") > 0 {
		add("LifeFlaskRecovery", modifier.More, 30)
		add("ManaFlaskRecovery", modifier.More, 30)
	}
	if base("SceptreTalisman") > 0 {
		add("Spirit", modifier.More, -50)
	}
	if base("DoubleTotems") > 0 {
		if flags["totemSkill"] {
			add("NoChargeSpend", modifier.Base, 1)
		}
		add("SpiritReserved", modifier.Base, 75*configured(m, "nearTotems", 0))
	}
}

func (r combatMods) skillTypes(flags native.Conditions) {
	base, add, mods := r.base, r.add, &r.Modifiers
	if base("ShareCompanionDamage") > 0 {
		add("Damage", modifier.Increase, mods.Resolve("CompanionDamage", nil).Increased)
	}
	if flags["enemyBrokenArmour"] && base("BreakMaim") > 0 {
		flags["enemyMaimed"] = true
	}
	if flags["ambushing"] {
		if base("AmbushPoison") > 0 {
			add("PoisonChance", modifier.Base, 100)
		}
		add("CritBonus", modifier.Increase, mods.Resolve("AmbushCritBonus", nil).Increased)
	}
	if flags["commandSkill"] {
		add("MinionDamage", modifier.Increase, mods.Resolve("MinionCommandDamage", nil).Increased)
		add("CooldownRecovery", modifier.Increase, mods.Resolve("MinionCommandCooldown", nil).Increased)
	}
	if flags["companionSkill"] {
		add("MinionAttackSpeed", modifier.Increase, mods.Resolve("CompanionAttackSpeed", nil).Increased)
		if base("CompanionOnslaught") > 0 {
			add("MinionAttackSpeed", modifier.Increase, 20)
		}
	}
	if flags["ballistaSkill"] {
		add("Damage", modifier.Increase, mods.Resolve("BallistaDamage", nil).Increased)
		add("Speed.attack", modifier.Increase, mods.Resolve("BallistaAttackSpeed", nil).Increased)
		add("CritBonus", modifier.Increase, mods.Resolve("BallistaCritBonus", nil).Increased)
	}
	if flags["totemSkill"] {
		add("ManaCostEfficiency", modifier.Increase, mods.Resolve("TotemCostEfficiency", nil).Increased)
		add("SkillDuration", modifier.Increase, mods.Resolve("TotemDuration", nil).Increased)
	}
	if flags["hazardSkill"] {
		add("SkillDuration", modifier.Increase, mods.Resolve("HazardDuration", nil).Increased)
	}
	if flags["offeringSkill"] {
		add("SkillDuration", modifier.Increase, mods.Resolve("OfferingDuration", nil).Increased)
	}
	if flags["createssanddiskSkill"] {
		add("SkillArea", modifier.Increase, mods.Resolve("SandDiskArea", nil).Increased)
	}
}

func (r combatMods) otherEffects(m build.Model, flags native.Conditions) {
	base, add := r.base, r.add
	if base("DefilerCrit") > 0 {
		add("CritChance", modifier.Increase, base("DefilerCrit"))
	}
	if base("SatiatedOnslaught") > 0 {
		add("Speed", modifier.Increase, 20)
		add("MovementSpeed", modifier.Increase, 10)
	}
	if base("RecentMaxResist") > 0 {
		for _, element := range []string{"Fire", "Cold", "Lightning"} {
			if flags[strings.ToLower(element)+"Recently"] {
				add(element+"ResistMax", modifier.Base, base("RecentMaxResist"))
			}
		}
	}
	if v := base("MinimumPower"); v > 0 {
		r.Stats["WarcryPower"] = max(v, configured(m, "warcryPower", 0))
		assumption(r.Result, "tree.warcryPower", "Минимум мощи клича взят из описания GGG (10). В поле клиента указано 20.")
	}
}

func clientRecovery(m build.Model, r *calculation.Result) {
	mods, s := r.Modifiers, r.Stats
	base := func(k string) float64 { return mods.Resolve(k, nil).Base }
	if base("ShieldForArmour")+base("ArmourRecoup") > 0 {
		s["CurrentShieldForArmour"] = min(s["EnergyShield"], configured(m, "initialShield", s["EnergyShield"]))
	}
	if base("OverflowRegen") > 0 {
		missing := max(0, s["LifeUnreserved"]-configured(m, "initialLife", s["LifeUnreserved"]))
		s["ShieldFromRegenFirstSecond"] = max(0, s["LifeRegenPerSecond"]-missing)
	}
	if base("LifeRecharge") > 0 {
		rate := mods.Resolve("EnergyShieldRechargeRate", nil)
		rate.Base = 0
		s["LifeRechargePerSecond"] = rate.Apply(s["Life"]*clientmeta.Rates().ShieldPerMinutePct/6000, modifier.Exact)
		s["LifeRechargeDelay"] = s["EnergyShieldRechargeDelay"]
	}
	if base("LifeRecharge")+base("ArmourRecoup")+base("OverflowRegen") > 0 {
		s["EnergyShieldRechargePerSecond"] = 0
	}
	if base("VaalPact")+base("LockLife") > 0 {
		s["LifeRegenPerSecond"] = 0
		delete(s, "LifeRechargePerSecond")
		delete(s, "ShieldFromRegenFirstSecond")
	}
	for _, key := range []string{"AdaptationSeconds", "OverflowRegen", "LockLife", "CompanionIntercept"} {
		if v := base(key); v > 0 {
			s[key] = v
		}
	}
	if base("DoubleAdaptation") > 0 {
		s["AdaptationReduction"] *= 2
	}
	if base("Nightguard") > 0 {
		s["MaximumNightguard"] = 100 + 10*float64(max(1, m.Level))
	}
	if base("ManaFlaskAsLife") > 0 && base("VaalPact") == 0 {
		s["ManaFlaskLifeRecovery"] = s["ManaFlaskAmount"] * base("ManaFlaskAsLife") / 100
	}
	if base("LifeFlaskAsMana") > 0 {
		s["LifeFlaskManaRecovery"] = s["LifeFlaskAmount"] * base("LifeFlaskAsMana") / 100
	}
	if base("ShareLifeFlask") > 0 {
		s["CompanionFlaskRecovery"] = s["LifeFlaskAmount"]
	}
	if base("LifeOnKillPct")+base("ManaOnKillPct") > 0 {
		s["LifeRecoveryOnKill"] = s["Life"] * base("LifeOnKillPct") / 100
		s["ManaRecoveryOnKill"] = s["Mana"] * base("ManaOnKillPct") / 100
	}
}

// Альтернативы применяются только к свободным узлам характеристики.
// Уже выбранные сила, ловкость и интеллект не переопределяются.
func travelChoices(m build.Model, r *calculation.Result, nodes []int, choices map[int]string) {
	if m.Config["travelDamage"].Value == "" && m.Config["travelDefence"].Value == "" && m.Config["travelCost"].Value == "" {
		return
	}
	if !earlyPassives(m).Resolve("AttributeAlternatives", nil).Known {
		return
	}
	var free []int
	for _, id := range nodes {
		if choices[id] != "" {
			continue
		}
		n, err := native.Lookup(m.Class, m.AscendancyID, id)
		if err == nil && n.Choice {
			free = append(free, id)
		}
	}
	for _, k := range []string{"travelDamage", "travelDefence", "travelCost"} {
		count := configured(m, k, 0)
		if count > float64(len(free)) {
			missing(r, k, "Недостаточно узлов без выбранной характеристики.")
			continue
		}
		for range int(max(0, count)) {
			choices[free[0]] = k
			free = free[1:]
		}
	}
}

func situationalBonuses(m build.Model, r *calculation.Result, f native.Conditions, early modifier.List) {
	has := func(k string) bool { return early.Resolve(k, nil).Known }
	add := func(key, kind string, v float64) { r.Modifiers.Add(key, kind, v, "tree.situation") }
	if has("NoCharm") {
		f["usingCharm"] = false
	}
	if has("Embankment") {
		if f["artilleryAura"] {
			add("Speed", modifier.Increase, 20)
		}
		if f["siegeAura"] && f["enemyImmobilised"] {
			add("Damage", modifier.More, 25)
		}
		if f["mortarAura"] {
			add("GainFire", modifier.Base, 25)
		}
		if f["shockwaveAura"] {
			add("SkillArea", modifier.Increase, 30)
		}
		if f["warriorAura"] {
			add("GloryGeneration", modifier.Increase, 40)
		}
		if f["effigyAura"] {
			add("DotDamage", modifier.Increase, 40)
		}
	}
	if has("PowerKillstreak") {
		power := configured(m, "basePowerKills", 0)
		if power >= 25 {
			add("Evasion", modifier.More, 15)
			add("EnergyShield", modifier.More, 15)
		}
		if power >= 100 && f["openingBlow"] {
			add("OpeningLife", modifier.Base, 5)
		}
		if power >= 150 && f["enemyInPresence"] {
			add("Haunted", modifier.Base, 1)
		}
		if power >= 250 {
			add("Speed", modifier.Increase, 8)
		}
		if power >= 1000 && f["enemyUnique"] {
			add("Cull", modifier.Base, 1)
			add("CullThreshold", modifier.Increase, 100)
		}
	}
	if has("SoaringGroundSeconds") && f["soaringGround"] {
		add("Evasion", modifier.Increase, 30)
		if !f["notFullLife"] {
			add("Damage", modifier.Increase, 40)
		}
		add("Speed", modifier.Increase, 20)
		add("MovementSpeed", modifier.Increase, 10)
	}
	if f["ravenous"] && has("RavenousSeconds") {
		add("LifeLeechAmount", modifier.More, 100)
	}
	if f["enemyBrokenArmour"] && has("BreakMaim") {
		f["enemyMaimed"] = true
		add("EnemyEvasion", modifier.Increase, -15)
	}
	if configured(m, "baseStanceTime", 0) >= 8 {
		return
	}
	sand := f["onSandStance"] && has("SarnSeconds")
	blood := f["onBloodStance"] && has("TheopolisSeconds")
	if sand {
		add("Evasion", modifier.Increase, 30)
		add("Speed", modifier.Increase, 10)
	}
	if blood {
		add("Armour", modifier.Increase, 30)
		add("BleedFaster", modifier.Increase, 10)
	}
	if sand && blood {
		add("Speed", modifier.Increase, 5)
		add("BleedFaster", modifier.Increase, 5)
	}
}
