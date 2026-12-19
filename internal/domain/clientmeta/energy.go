package clientmeta

// Источник энергии берём из основного действия, цену и урон вложенных
// чар — из связанной поддержки. В клиенте энергия событий хранится в сотых.
func actionTrigger(id string) (Trigger, bool) {
	chains := Actions(id)
	if len(chains) != 1 || chains[0].Unused || len(chains[0].Linked) != 1 {
		return Trigger{}, false
	}
	root, link := chains[0].Root, chains[0].Linked[0]
	if root.Kind != "trigger" || len(root.Parts) != 1 || len(link.Parts) != 1 {
		return Trigger{}, false
	}
	p, s := root.Parts[0], link.Parts[0]
	t := Trigger{MSPerEnergy: s.Stats["generic_ongoing_trigger_1_maximum_energy_per_Xms_total_cast_time"], Damage: s.Stats["trigger_meta_gem_damage_+%_final"]}
	if t.MSPerEnergy <= 0 {
		return Trigger{}, false
	}
	v := func(k string) float64 { return p.Stats[k] / 100 }
	switch root.ID {
	case "MetaCastCurseOnBlockPlayer":
		t.Block = v("cast_on_block_gain_X_centienergy_on_block")
		t.CursesOnly = true
	case "MetaCastOnMeleeKillPlayer":
		t.Kill = v("cast_on_melee_kill_gain_X_centienergy_per_monster_power_on_melee_kill")
	case "MetaReapersInvocationPlayer":
		t.Kill = v("melee_kill_invocation_gain_X_centienergy_per_monster_power_on_melee_kill")
	case "MetaElementalInvocationPlayer":
		t.Freeze = v("elemental_invocation_gain_X_centienergy_per_monster_power_on_freeze")
		t.Shock = v("elemental_invocation_gain_X_centienergy_per_monster_power_on_shock")
		t.Ignite = v("elemental_invocation_gain_X_centienergy_per_monster_power_on_ignite")
	case "MetaBarrierInvocationPlayer":
		t.ShieldCost = p.Stats["barrier_invocation_gain_1_energy_per_X_energy_shield_damage_taken_when_hit"]
	case "MetaCastOnMeleeStunPlayer":
		t.Stun = v("cast_on_melee_stun_gain_X_centienergy_per_monster_power_on_stun")
		t.Heavy = v("cast_on_melee_stun_gain_X_centienergy_per_monster_power_on_heavy_stun")
	case "MetaCastOnDodgePlayer":
		t.Metre = 10 * v("cast_on_dodge_roll_gain_X_centienergy_per_unit_travelled_while_dodge_rolling")
	case "MetaCastWhenStunnedPlayer":
		t.Stunned = v("cast_when_stunned_gain_X_centienergy_when_stunned")
	case "MetaCastWhenDamageTakenPlayer":
		t.Hit = v("cast_on_damage_taken_gain_X_centienergy_when_hit")
	case "MetaCastOnCharmUsePlayer":
		t.Charm = v("cast_on_using_charm_gain_X_centienergy_per_charm_charge_used_on_using_charm")
	case "MetaCastOnMinionDeathPlayer":
		t.MinionCost = p.Stats["cast_on_minion_death_gain_1_energy_per_X_minion_relative_defensiveness_%"]
	case "MetaCastFireSpellOnHitPlayer", "MetaCastLightningSpellOnHitPlayer":
		t.Element = "Fire"
		if root.ID == "MetaCastLightningSpellOnHitPlayer" {
			t.Element = "Lightning"
		}
		t.Melee = v("cast_fire_spell_on_hit_gain_X_centienergy_per_monster_power_on_hit") + v("cast_lightning_spell_on_hit_gain_X_centienergy_per_monster_power_on_hit")
	case "MetaSpellslingerPlayer":
		t.CastMS = v("spellslinger_invocation_gain_X_centienergy_per_10ms_base_cast_time") / 10
	case "MetaManaforgedInvocationPlayer":
		t.ManaCost = p.Stats["manaforged_invocation_gain_1_energy_per_X_upfront_mana_cost_of_attack"]
	default:
		return Trigger{}, false
	}
	t.Increase = s.Stats["damage_+%"]
	t.Free = s.Has("no_cost")
	t.Cap = p.Stats["generic_ongoing_trigger_maximum_energy"]
	t.Gain = map[int]float64{}
	for level, stats := range p.Values {
		t.Gain[level] = stats["energy_generated_+%"]
	}
	if len(root.Quality) > 0 {
		t.Quality = map[string]float64{"energy": root.Quality["energy_generated_+%"], "reservation": root.Quality["base_reservation_efficiency_+%"], "capacity": root.Quality["generic_ongoing_trigger_maximum_energy"]}
	}
	return t, true
}
