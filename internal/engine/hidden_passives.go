package engine

import (
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Эти результаты относятся к отдельному событию. Не прибавляем их
// к постоянному урону или к запасу здоровья персонажа.
func (c clientScenario) hiddenPassives() {
	c.hiddenRates()
	c.flaskEvents()
	for _, kind := range []string{"Frenzy", "Power", "Endurance"} {
		c.chargeGain(kind)
	}
	if c.has("AvoidHitDeath") {
		c.s["SurvivalChanceOnLethalHitPct"] = 100 * c.chance("AvoidHitDeath")
	}
	if c.has("PersistentExposure") && c.flags["enemyElementalAilment"] {
		c.s["ExposureExpiryPaused"] = 1
	}
	if c.has("MasterArenaSeconds") && c.flags["bothChampions"] {
		c.s["MasterArenaDuration"] = c.base("MasterArenaSeconds")
	}
}

func (c clientScenario) hiddenRates() {
	c.scale("AllyCastSpeed", "allyBaseCasts", "AllyCastsPerSecond")
	c.scale("BleedOnSelf", "bleedOnSelfDps", "BleedOnSelfDPS")
	c.scale("NonDamagingOnSelf", "nonDamagingOnSelf", "IncomingNonDamagingMagnitudePct")
	c.rate("ArchonRecoveryRate", "baseArchonRecovery", "ArchonRecoverySeconds")
	c.rate("RageLossStart", "rageLossDelay", "RageLossDelaySeconds")
	if c.has("CorruptedBloodRemovalPct") {
		c.s["CorruptedBloodRemovedPerSecond"] = c.s["Life"] * c.chance("CorruptedBloodRemovalPct")
	}
	if c.has("AllyRegenFromLife") {
		c.s["AllyLifeRegenFromHero"] = c.s["Life"] * c.chance("AllyRegenFromLife")
	}
	if c.has("StealthRechargeSeconds") && c.m.Config["stealthShieldDelay"].Value != "" {
		c.s["ShieldDelayOnEnteringStealth"] = max(0, c.input("stealthShieldDelay")+c.base("StealthRechargeSeconds"))
	}
	if c.has("MinionGainElementalAsChaos") && c.m.Config["minionElementalHit"].Value != "" {
		c.s["MinionExtraChaosBase"] = c.input("minionElementalHit") * c.chance("MinionGainElementalAsChaos")
	}
}

func (c clientScenario) flaskEvents() {
	if c.flags["lifeFlaskUsed"] {
		if c.has("FlaskRemovePoison") {
			c.s["PoisonRemovedOnLifeFlask"] = 1
		}
		if c.has("VampiricNextStrike") {
			c.s["NextStrikeVampiricallyBoosted"] = 1
		}
	}
	if c.flags["flaskUsed"] && c.has("FlaskOnslaughtSeconds") {
		c.s["OnslaughtDurationOnFlask"] = c.base("FlaskOnslaughtSeconds")
	}
	if c.flags["lowManaAtFlask"] && c.flags["manaFlaskUsed"] && c.has("LowManaFlaskPersists") {
		c.s["ManaFlaskContinuesAtFull"] = 1
	}
	if c.has("ManaFlaskBelowTen") && c.m.Config["manaFlaskCharges"].Value != "" {
		c.s["ExtraManaFlaskCharges"] = bonusFlaskCharges(0, c.seconds, c.input("manaFlaskCharges"), c.s["ManaFlaskChargesPerSecond"], manaFlaskBonusRate(c.mods))
	}
}

// Математическое ожидание после одного получения заряда.
func (c clientScenario) chargeGain(kind string) {
	chance := "Max" + kind + "Chance"
	if !c.has(chance) {
		return
	}
	cap := max(0, clientmeta.Recovery().ChargeLimit+c.base("Max"+kind+"Charges"))
	current := c.input(strings.ToLower(kind) + "Charges")
	ordinary := min(cap, current+1)
	c.s["Expected"+kind+"ChargesOnGain"] = ordinary + (cap-ordinary)*c.chance(chance)
}
