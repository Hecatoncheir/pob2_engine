package native

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
)

// Все многосоставные эффекты проверяем по полному тексту экспорта.
var fixedProtection = map[string][]struct {
	stat, kind string
	value      float64
}{
	"can allocate passive skills from the sorceress's starting point": {{"SorceressStart", modifier.Base, 1}},
	"can allocate passive skills from the warrior's starting point":   {{"WarriorStart", modifier.Base, 1}},
	"grants 4 passive skill points":                                   {{"PassiveBonus", modifier.Base, 4}},
	"trigger elemental expression on melee critical hit":              {{"ElementalExpression", modifier.Base, 1}},
	"non-keystone passive skills in very large radius of allocated keystone passive skills can be allocated without being connected to your tree": {{"EntwinedRadius", modifier.Base, EntwinedRadius}},
	"10% chance to aggravate bleeding on targets you hit with attacks":                                                                            {{"AggravateOnAttack", modifier.Base, 10}},
	"martial weapons have 30% reduced attribute requirements":                                                                                     {{"MartialRequirements", modifier.Increase, -30}},
	"life leech recovers based on your fire damage as well as physical damage":                                                                    {{"FireLifeLeech", modifier.Base, 1}},
	"cold damage from hits also contributes to flammability and ignite magnitudes":                                                                {{"ColdIgnite", modifier.Base, 1}},
	"hits from your sand disks inflict 1 wind blade":                                                                                              {{"WindBladeOnDisk", modifier.Base, 1}},
	"attacks gain added physical damage equal to 15% of their life cost":                                                                          {{"LifeCostPhysical", modifier.Base, 15}},
	"using a mana flask grants guard equal to 100% of flask's recovery amount for 4 seconds":                                                      {{"ManaFlaskGuardPct", modifier.Base, 100}, {"ManaFlaskGuardDuration", modifier.Base, 4}},
	"inevitable critical hits": {{"InevitableCritical", modifier.Base, 1}},
	"every third slam skill that doesn't create fissures which you use yourself causes 3 additional aftershocks ahead and to each side of the initial area": {{"CascadeAftershocks", modifier.Base, 3}},
	"choose a culture from which to learn and unlock passive benefits":                                                                                      {{"CultureChoice", modifier.Base, 1}},
	"no inherent loss of rage":                      {{"NoRageLoss", modifier.Base, 1}},
	"regenerate 6% of your maximum rage per second": {{"RageRegenPct", modifier.Base, 6}},
	"increases and reductions to mana regeneration rate also apply to rage regeneration rate": {{"ManaToRageRegen", modifier.Base, 1}},
	"skills have +5 to rage cost": {{"RageCost", modifier.Base, 5}},

	"cannot inflict non-necrotic poison on targets already inflicted with non-necrotic poison":                                                       {{"PoisonLock", modifier.Base, 1}},
	"non-necrotic poison you inflict has 50% chance to be re-inflicted as necrotic poison after expiring, with an unscalable duration of 16 seconds": {{"NecroticChance", modifier.Base, 50}, {"NecroticDuration", modifier.Base, 16}},

	"life leech recovers based on your elemental damage as well as physical damage":                                                 {{"ElementalLifeLeech", modifier.Base, 1}},
	"spells which do not already consume power charges consume a power charge if able to deal 40% more damage":                      {{"PowerSpellMore", modifier.Base, 40}},
	"every 10 rage also grants 12% increased physical damage":                                                                       {{"PhysicalPerTenRage", modifier.Increase, 12}},
	"enemies are maimed for 4 seconds after becoming unpinned":                                                                      {{"UnpinMaimSeconds", modifier.Base, 4}},
	"enemies pinned by you cannot deal critical hits":                                                                               {{"PinnedCannotCrit", modifier.Base, 1}},
	"offerings cannot be damaged if they have been created recently":                                                                {{"OfferingProtectionSeconds", modifier.Base, 4}},
	"you can equip a focus while wielding a staff":                                                                                  {{"StaffFocus", modifier.Base, 1}},
	"curses you inflict have infinite duration":                                                                                     {{"InfiniteCurseDuration", modifier.Base, 1}},
	"you can apply an additional curse":                                                                                             {{"ExtraCurse", modifier.Base, 1}},
	"skills can store up to double their maximum glory":                                                                             {{"GloryCapacity", modifier.More, 100}},
	"gain arcane surge when you shapeshift to human form after\nbeing shapeshifted for at least 8 seconds":                          {{"SurgeAfterShift", modifier.Base, 8}},
	"dodging can expend up to 3 owl feathers, granting primal bounty 100% more\nempowerment effect per additional feather expended": {{"FeatherRollLimit", modifier.Base, 3}, {"BountyMorePerFeather", modifier.Base, 100}},
	"cannot be heavy stunned while sprinting":                                                                                       {{"SprintStunImmunity", modifier.Base, 1}},
	"ignore all movement penalties from armour":                                                                                     {{"ArmourMovementImmune", modifier.Base, 1}},
	"intimidate enemies in your presence on kill":                                                                                   {{"IntimidateOnKill", modifier.Base, 4}},
	"parried debuff lasts for an additional +1 second":                                                                              {{"ExtraParriedSeconds", modifier.Base, 1}},
	"your strikes are vampirically boosted once every 6 seconds":                                                                    {{"VampiricInterval", modifier.Base, 6}},
	"walk the paths not taken":                                                                                                      {{"UnseenPath", modifier.Base, 1}},
	"20% of blood loss on enemies leeched as life on killing blow":                                                                  {{"BloodLossLeechPct", modifier.Base, 20}},
	"final strikes can be performed twice in succession":                                                                            {{"RepeatFinalStrike", modifier.Base, 1}},
	"100% surpassing chance per enemy power to gain mountain's teachings on immobilising an enemy, up to a maximum of 30\nlose a mountain's teaching when you are hit, or when you use or sustain an attack that benefits from mountain's teachings": {{"TeachingLimit", modifier.Base, 30}, {"TeachingTimeout", modifier.Base, 20}},

	"you discovered maligaro's workshop and stole the black venom, granting:": {{"BlackVenom", modifier.Base, 1}},
	"• impales inflicted are spectral":                                        {{"SpectralImpalePct", modifier.Base, 60}, {"SpectralRadius", modifier.Base, 1.5}},
	"• chaos area damage dealt when extracting impales inflicts neurotoxin":   {{"Neurotoxin", modifier.Base, 1}},

	"gem quality grants socketed skills an additional effect":                      {{"AdvancedQuality", modifier.Base, 1}},
	"gain the benefits of bonded modifiers on runes and idols":                     {{"BondedModifiers", modifier.Base, 1}},
	"when you consume a charge, trigger elemental surge to gain 1 fire surge":      {{"FireSurgePerCharge", modifier.Base, 1}},
	"when you consume a charge, trigger elemental surge to gain 1 cold surge":      {{"ColdSurgePerCharge", modifier.Base, 1}},
	"when you consume a charge, trigger elemental surge to gain 1 lightning surge": {{"LightningSurgePerCharge", modifier.Base, 1}},

	"gloves you equip have their base type transformed to fists of stone while equipped, and\ntheir explicit modifiers are transformed into more powerful related modifiers": {{"Stonefist", modifier.Base, 1}},
	"gain an additional weapon set\nselect 1 free weapon mastery for each weapon set":                                                                                        {{"AdditionalWeaponSet", modifier.Base, 1}},
	"unique tamed beasts are possessed by random azmeri spirits, changing every 20 seconds":                                                                                  {{"BeastSpiritInterval", modifier.Base, 20}},

	"take 30% less damage": {{"DamageTaken", modifier.More, -30}},
	"4 seconds after being damaged by an enemy hit, take damage equal to 30% of that hit's damage":                                                             {{"PhasedDelay", modifier.Base, 4}, {"PhasedPct", modifier.Base, 30}},
	"generate 1 glory when you kill an enemy":                                                                                                                  {{"GloryPerKill", modifier.Base, 1}},
	"damaging spells consume a power charge if able to trigger abyssal apparition":                                                                             {{"ApparitionOnCast", modifier.Base, 1}},
	"skeletal minions you would create instead grant you umbral souls for each minion you would have created":                                                  {{"UmbralPerSkeleton", modifier.Base, 1}},
	"unlocks: soul contracts\nunique bosses drop prospero's coins when slain\nyou can equip up to 2 prospero's coins":                                          {{"SoulContracts", modifier.Base, 1}, {"ProsperoCoinLimit", modifier.Base, 2}},
	"can tattoo runes onto your body, gaining\nadditional rune-only sockets:\n• 1 helmet socket\n• 2 body armour sockets\n• 1 gloves socket\n• 1 boots socket": {{"HelmetRuneSockets", modifier.Base, 1}, {"BodyRuneSockets", modifier.Base, 2}, {"GlovesRuneSockets", modifier.Base, 1}, {"BootsRuneSockets", modifier.Base, 1}},

	"skills gain a base life cost equal to base mana cost":                               {{"AdditionalLifeCost", modifier.Base, 1}},
	"can only use a normal body armour":                                                  {{"NormalBodyOnly", modifier.Base, 1}},
	"evasion rating from equipped helmet, gloves and boots is doubled":                   {{"DoubleOuterEvasion", modifier.Base, 1}},
	"evasion rating from equipped body armour is halved":                                 {{"HalfBodyEvasion", modifier.Base, 1}},
	"+2 to armour per 1 item energy shield on equipped boots":                            {{"ArmourPerBootES", modifier.Base, 2}},
	"+1 to evasion rating per 1 item energy shield on equipped helmet":                   {{"EvasionPerHelmetES", modifier.Base, 1}},
	"+1 to spirit for every 8 item energy shield on equipped body armour":                {{"SpiritPerBodyES", modifier.Base, 8}},
	"+1 to spirit for every 20 evasion rating on equipped body armour":                   {{"SpiritPerBodyEvasion", modifier.Base, 20}},
	"cannot gain spirit from equipment":                                                  {{"NoEquipmentSpirit", modifier.Base, 1}},
	"defend with 200% of armour against critical hits":                                   {{"CriticalArmour", modifier.More, 100}},
	"defend with 150% of armour against hits from enemies that are further than 6m away": {{"DistantArmour", modifier.More, 50}},
	"body armour grants unaffected by damaging ailments":                                 {{"Body.DamagingAilmentUnaffected", modifier.Base, 1}},

	"grants skill: <underline>{life remnants}":                                                     {{"LifeRemnantsGranted", modifier.Base, 1}},
	"successfully parrying a melee hit grants 40% increased damage to your next projectile attack": {{"AfterMeleeParry", modifier.Increase, 40}},
	"successfully parrying a projectile hit grants 40% increased damage to your next melee attack": {{"AfterProjectileParry", modifier.Increase, 40}},
	"double the number of your poisons that targets can be affected by at the same time":           {{"DoublePoison", modifier.Base, 1}},
	"targets can be affected by two of your shocks at the same time":                               {{"ShockLimit", modifier.Base, 2}},
	"targets can be affected by two of your chills at the same time":                               {{"ChillLimit", modifier.Base, 2}},
	"critical hits ignore non-negative enemy monster elemental resistances":                        {{"CritIgnorePositive", modifier.Base, 1}},
	"leech recovers based on chaos damage as well as physical damage":                              {{"ChaosLeech", modifier.Base, 1}},
	"grenade skills fire an additional projectile":                                                 {{"GrenadeExtra", modifier.Base, 1}},
	"non-instant skills with cooldowns have +1 cooldown use":                                       {{"ExtraCooldownUses", modifier.Base, 1}},
	"enemies blinded by you have 15% reduced critical hit chance":                                  {{"EnemyBlindCrit", modifier.Increase, -15}},
	"enemies blinded by you have 30% reduced critical hit chance":                                  {{"EnemyBlindCrit", modifier.Increase, -30}},
	"you have stolen sight while a blinded enemy is in your presence":                              {{"StolenSight", modifier.Base, 1}},

	"persistent buffs have 50% less reservation":                                                       {{"PersistentBuffCost", modifier.More, -50}},
	"base critical hit chance for spells is 15%":                                                       {{"SpellBaseCrit", modifier.Base, 15}},
	"15% increased spell damage while you have arcane surge":                                           {{"SurgeSpellDamage", modifier.Increase, 15}},
	"25% increased mana cost efficiency while on low mana":                                             {{"LowManaEfficiency", modifier.Increase, 25}},
	"16% increased mana regeneration rate while not on low mana":                                       {{"NotLowManaRegen", modifier.Increase, 16}},
	"40% more energy shield recharge rate while on low energy shield":                                  {{"LowShieldRecharge", modifier.More, 40}},
	"enemies in your presence are slowed by 20%":                                                       {{"PresenceSlow", modifier.Base, 20}},
	"projectiles deal 15% increased damage with hits against enemies further than 6m":                  {{"DistantProjectile", modifier.Increase, 15}},
	"regenerate 5% of maximum life over 1 second when stunned":                                         {{"LifePerStunPct", modifier.Base, 5}},
	"gain guard for 4 seconds equal to 25% of damage blocked":                                          {{"BlockedGuardPct", modifier.Base, 25}, {"BlockedGuardDuration", modifier.Base, 4}},
	"life flasks applied to you grant guard for 4 seconds equal to 8% of the life recovery they apply": {{"FlaskGuardPct", modifier.Base, 8}, {"FlaskGuardDuration", modifier.Base, 4}},
	"gain 25% of cold damage as extra fire damage":                                                     {{"FireFromCold", modifier.Base, 25}},

	"every 2 rage also grants 1% more spell damage":                            {{"RageSpellStep", modifier.Base, 2}},
	"empowered attacks deal 16% increased damage":                              {{"EmpoweredDamage", modifier.Increase, 16}},
	"20% increased damage for each type of elemental ailment on enemy":         {{"DamagePerElementalAilment", modifier.Increase, 20}},
	"100% increased stun threshold for each time you've been stunned recently": {{"ThresholdPerStun", modifier.Increase, 100}},
	"3% increased attack speed per enemy within 2 metres":                      {{"SpeedPerNear", modifier.Increase, 3}},
	"5% increased physical damage per blinded enemy in your presence":          {{"PhysicalPerBlind", modifier.Increase, 5}},
	"opening blows have 45% increased critical damage bonus":                   {{"OpeningCritBonus", modifier.Increase, 45}},
	"opening blows deal 24% increased damage":                                  {{"OpeningDamage", modifier.Increase, 24}},
	"life flasks also recover mana\nmana flasks also recover life":             {{"SharedFlaskRecovery", modifier.Base, 1}},

	"warcries empower an additional attack":                           {{"WarcryEmpowerLimit", modifier.Base, 1}},
	"skills which require glory generate 1 glory every 2 seconds":     {{"GloryPerSecond", modifier.Base, .5}},
	"gain a stack of jade every second":                               {{"JadePerSecond", modifier.Base, 1}},
	"carry a chest which adds 20 inventory slots":                     {{"ExtraInventorySlots", modifier.Base, 20}},
	"your speed is unaffected by slows":                               {{"UnaffectedBySlows", modifier.Base, 1}},
	"gain 1 glory when you kill an enemy":                             {{"GloryPerKill", modifier.Base, 1}},
	"enemies you curse are hindered, with 15% reduced movement speed": {{"CurseHinder", modifier.Base, 15}},
	"fissures branch an additional time":                              {{"ExtraFissureBranches", modifier.Base, 1}},
	"inherent loss of rage is 25% slower":                             {{"RageLoss", modifier.More, -25}},
	"chance to hit with attacks can exceed 100%\ngain additional critical hit chance equal to 25% of excess chance to hit with attacks": {{"ExcessAccuracyCrit", modifier.Base, 25}},

	"skills lose combo 20% slower":                     {{"ComboLoss", modifier.More, -20}},
	"gain tailwind on skill use":                       {{"TailwindOnUse", modifier.Base, 1}},
	"grants sands of time":                             {{"SandsOfTime", modifier.Base, 1}},
	"culling strike":                                   {{"CullingStrike", modifier.Base, 1}},
	"your hits are crushing blows":                     {{"CrushingBlows", modifier.Base, 1}},
	"enemy critical hit chance against you is unlucky": {{"UnluckyEnemyCrit", modifier.Base, 1}},
	"damage of enemies hitting you is unlucky":         {{"IncomingUnlucky", modifier.Base, 100}},
	"when you gain combo, gain an additional combo":    {{"ExtraCombo", modifier.Base, 1}},
	"-0.2 seconds to current energy shield recharge delay per combo expended when using skills": {{"RechargePerCombo", modifier.Base, .2}},
	"targets cursed by you have 100% reduced life regeneration rate":                            {{"CursedRegen", modifier.Increase, -100}},
	"targets cursed by you have at least 15% of life reserved":                                  {{"CursedReserved", modifier.Base, 15}},

	"life flask effects are not removed when unreserved life is filled\nlife flask effects do not queue": {{"LifeFlaskPersists", modifier.Base, 1}, {"LifeFlaskNoQueue", modifier.Base, 1}},
	"hit damage is taken from mana before life if your current mana is higher than your current life":    {{"HigherManaFirst", modifier.Base, 1}},
	"+40 to spirit for each of your empty charm slots":                                                   {{"EmptyCharmSpirit", modifier.Base, 40}},
	"for each colour of socketed support gem that is most numerous, gain:\n•red: hits against you have no critical damage bonus\n•blue: skills have 30% less cost\n•green: 40% less movement speed penalty from using skills while moving": {{"SupportMajority", modifier.Base, 1}},
	"+1% to maximum cold resistance per 3 blue support gems socketed":       {{"ColdPerBlue", modifier.Base, 3}},
	"+1% to maximum fire resistance per 3 red support gems socketed":        {{"FirePerRed", modifier.Base, 3}},
	"+1% to maximum lightning resistance per 3 green support gems socketed": {{"LightningPerGreen", modifier.Base, 3}},
	"elemental damage also contributes to bleeding magnitude":               {{"ElementalBleed", modifier.Base, 1}},
	"immune to corrupted blood":                                             {{"CorruptedBloodImmune", modifier.Base, 1}},
	"10% increased life recovery rate per 5% missing unreserved life":       {{"RecoveryPerFive", modifier.Increase, 10}},
	"martial weapons have 20% reduced attribute requirements":               {{"MartialRequirements", modifier.Increase, -20}},
	"+1 ring slot": {{"ExtraRing", modifier.Base, 1}},

	"warcries do not expend their cooldown when used":                                                                                                    {{"FreeWarcryCooldown", modifier.Base, 1}},
	"warcries explode corpses dealing 25% of their life as physical damage":                                                                              {{"WarcryCorpse", modifier.Base, 25}},
	"totems die 6 seconds after their life is reduced to 0":                                                                                              {{"TotemDeathDelay", modifier.Base, 6}},
	"minions gain 20% increased movement speed if they have dealt a critical hit recently":                                                               {{"RecentMinionSpeed", modifier.Increase, 20}},
	"all damage from hits contributes to chill magnitude":                                                                                                {{"AllChill", modifier.Base, 1}},
	"enemies have maximum concentration equal to 30% of their maximum life":                                                                              {{"ConcentrationLimit", modifier.Base, 30}},
	"break enemy concentration on hit equal to 100% of damage dealt":                                                                                     {{"ConcentrationDamage", modifier.Base, 100}},
	"enemies regain 10% of concentration every second if they haven't lost concentration in the past 5 seconds":                                          {{"ConcentrationRegen", modifier.Base, 10}, {"ConcentrationDelay", modifier.Base, 5}},
	"deal up to 40% more damage to enemies based on their missing concentration":                                                                         {{"DamagePerMissingConcentration", modifier.Base, 40}},
	"enemies you heavy stun while shapeshifted are intimidated for 6 seconds":                                                                            {{"ShapeshiftIntimidate", modifier.Base, 6}},
	"20% increased freeze buildup with empowered attacks":                                                                                                {{"EmpoweredFreeze", modifier.Increase, 20}},
	"gain 1 reaper's touch per power of slain rare or unique enemies":                                                                                    {{"ReaperPerPower", modifier.Base, 1}},
	"10% chance for enemies you kill to explode, dealing 100%\nof their maximum life as physical damage\nchance is doubled against undead and demons":    {{"KillExplosionChance", modifier.Base, 10}},
	"cursed enemies killed by you, or by allies in your presence, have a 33% chance to explode, dealing a quarter of their maximum life as chaos damage": {{"CurseExplosionChance", modifier.Base, 33}},
	"60% of evasion rating also grants elemental damage reduction":                                                                                       {{"ElementalFromEvasion", modifier.Base, 60}},

	"adapt to the highest elemental damage type of each hit you take":                                                                        {{"AdaptationLimit", modifier.Base, 3}},
	"10% less damage taken of each elemental damage type per matching adaptation":                                                            {{"AdaptationReduction", modifier.Base, 10}},
	"25% of life loss from hits is prevented, then that much life is lost over 4 seconds instead":                                            {{"DeferredLifePct", modifier.Base, 25}, {"DeferredLifeSeconds", modifier.Base, 4}},
	"5% of damage from hits is taken from your nearest totem's life before you":                                                              {{"TotemIntercept", modifier.Base, 5}},
	"sacrificing energy shield does not interrupt recharge":                                                                                  {{"SacrificeKeepsRecharge", modifier.Base, 1}},
	"sacrifice 5% of maximum energy shield when you cast a spell\nspells for which this sacrifice was fully made deal 30% more damage":       {{"SpellSacrificePct", modifier.Base, 5}, {"SpellSacrificeDamage", modifier.More, 30}},
	"attribute requirements of gems can be satisified by your highest attribute":                                                             {{"HighestGemAttribute", modifier.Base, 1}},
	"2% increased reservation efficiency of skills per idol in your equipment":                                                               {{"EfficiencyPerIdol", modifier.Increase, 2}},
	"companions deal 10% increased damage per idol in your equipment":                                                                        {{"CompanionPerIdol", modifier.Increase, 10}},
	"-4% to all elemental resistances per non-idol augment in your equipment":                                                                {{"PenaltyPerAugment", modifier.Base, -4}},
	"ignore attribute requirements to equip gloves":                                                                                          {{"IgnoreGloveRequirements", modifier.Base, 1}},
	"non-unique time-lost jewels have 40% increased radius":                                                                                  {{"TimeLostRadius", modifier.Increase, 40}},
	"repeatable spells have 20% chance to repeat an additional time":                                                                         {{"SpellRepeatChance", modifier.Base, 20}},
	"repeatable attacks have 20% chance to repeat an additional time":                                                                        {{"AttackRepeatChance", modifier.Base, 20}},
	"cascadable spells have 20% chance to echo":                                                                                              {{"CascadeChance", modifier.Base, 20}},
	"strikes deal splash damage":                                                                                                             {{"StrikeSplash", modifier.Base, 1}},
	"gain 4 valour every 2 seconds while a rare or unique monster is in your presence":                                                       {{"ValourInterval", modifier.Base, 2}, {"ValourAmount", modifier.Base, 4}},
	"gain 4 valour per 10 glory consumed":                                                                                                    {{"ValourPerTenGlory", modifier.Base, 4}},
	"gain a primal owl feather every 4 seconds, up to a maximum of 3\nexpend an owl feather when you dodge to trigger primal bounty":         {{"FeatherInterval", modifier.Base, 4}, {"FeatherLimit", modifier.Base, 3}},
	"gain a vivid wisp for every 10 metres you move, up to a maximum of 3\nexpend all vivid wisps to trigger vivid stampede when you attack": {{"WispDistance", modifier.Base, 10}, {"WispLimit", modifier.Base, 3}},
	"5% surpassing chance per monster power for freeze you inflict to be consumable +1 time before being removed":                            {{"ExtraFreezePerPower", modifier.Base, 5}},
	"25% chance on shocking enemies to created shocked ground":                                                                               {{"ShockGroundChance", modifier.Base, 25}},
	"on freezing enemies create chilled ground":                                                                                              {{"ChillGroundChance", modifier.Base, 100}},
	"when collecting an elemental infusion, gain another different elemental infusion":                                                       {{"ExtraInfusion", modifier.Base, 1}},
	"reveal weaknesses against rare and unique enemies":                                                                                      {{"RevealWeakness", modifier.Base, 1}},
	"trigger ancestral spirits when you summon a totem":                                                                                      {{"SpiritPerTotem", modifier.Base, 1}},
	"unique tamed beasts have 30% increased movement speed":                                                                                  {{"UniqueBeastMovement", modifier.Increase, 30}},
	"tame beast can capture unique beasts\ncan have up to one unique tamed beast summoned":                                                   {{"UniqueBeastLimit", modifier.Base, 1}},
	"+5 to maximum darkness":                                                 {{"MaxDarkness", modifier.Base, 5}},
	"hits with empowered attacks impale":                                     {{"EmpoweredImpale", modifier.Base, 100}},
	"ambushing hits inflict corrupted blood equal to 30% of damage":          {{"AmbushCorruptedBlood", modifier.Base, 30}},
	"totems only use skills when you fire an attack projectile":              {{"TotemNeedsProjectile", modifier.Base, 1}},
	"cannot be critically hit":                                               {{"CannotTakeCritical", modifier.Base, 1}},
	"maximum life is 1\nimmune to chaos damage and bleeding":                 {{"ChaosImmune", modifier.Base, 1}, {"BleedImmune", modifier.Base, 1}},
	"all damage is taken from mana before life\n50% less mana recovery rate": {{"ManaBeforeLife", modifier.Base, 100}, {"ManaRegenRate", modifier.More, -50}},
	"accuracy rating is doubled\nnever deal critical hits":                   {{"Accuracy", modifier.More, 100}, {"CannotCrit", modifier.Base, 1}},
	"gain accuracy rating equal to your intelligence":                        {{"AccuracyFromInt", modifier.Base, 100}},
	"grants skill: <underline>{virtuous barrier}":                            {{"VirtuousBarrier", modifier.Base, 1}},
	"inherent bonuses gained from attributes are doubled":                    {{"InherentBonus", modifier.More, 100}},
	"chance to evade is unlucky\nchance to deflect is lucky":                 {{"UnluckyEvade", modifier.Base, 1}, {"LuckyDeflect", modifier.Base, 1}},
	"enemies have an accuracy penalty against you based on distance":         {{"EnemyDistancePenalty", modifier.Base, 1}},
}

var protectionNumber = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)

var protectionRules = map[string]struct {
	stats, kind string
	sign        float64
}{
	"body armour grants #% increased maximum life":                              {"Body.Life", modifier.Increase, 1},
	"body armour grants #% increased strength":                                  {"Body.Str", modifier.Increase, 1},
	"body armour grants #% increased spirit":                                    {"Body.Spirit", modifier.Increase, 1},
	"body armour grants +#% to fire resistance":                                 {"Body.FireResist", modifier.Base, 1},
	"body armour grants #% of physical damage from hits taken as fire damage":   {"Body.PhysicalAsFire", modifier.Base, 1},
	"body armour grants +#% of armour also applies to elemental damage":         {"Body.ElementalArmour", modifier.Base, 1},
	"body armour grants +#% of armour also applies to chaos damage":             {"Body.ChaosArmour", modifier.Base, 1},
	"body armour grants #% increased thorns damage":                             {"Body.ThornsDamage", modifier.Increase, 1},
	"body armour grants #% increased glory generation":                          {"Body.GloryGeneration", modifier.Increase, 1},
	"body armour grants hits against you have #% reduced critical damage bonus": {"Body.IncomingCritBonus", modifier.Increase, -1},
	"body armour grants regenerate #% of maximum life per second":               {"Body.LifeRegenPct", modifier.Base, 1},
	"gain #% of evasion rating as extra ailment threshold":                      {"AilmentFromEvasion", modifier.Base, 1},
	"remnants you create have #% increased effect":                              {"RemnantEffect", modifier.Increase, 1},
	"#% more damage": {"Damage", modifier.More, 1},
	"regenerate #% of maximum life per second":                                        {"LifeRegenPct", modifier.Base, 1},
	"#% chance for attacks to maim on hit":                                            {"AttackMaim", modifier.Base, 1},
	"#% increased magnitude of bleeding you inflict with critical hits":               {"CriticalBleed", modifier.Increase, 1},
	"#% increased magnitude of non-damaging ailments you inflict with critical hits":  {"CriticalNonDamaging", modifier.Increase, 1},
	"+# to all attributes":                                                            {"Str Dex Int", modifier.Base, 1},
	"#% less attributes":                                                              {"Str Dex Int", modifier.More, -1},
	"#% increased chance to inflict ailments":                                         {"AilmentChance", modifier.Increase, 1},
	"gain # life per enemy killed":                                                    {"LifeGainKill", modifier.Base, 1},
	"recover #% of maximum mana on kill":                                              {"ManaGainKillPct", modifier.Base, 1},
	"#% increased block chance":                                                       {"BlockChance", modifier.Increase, 1},
	"+#% to block chance":                                                             {"BlockChance", modifier.Base, 1},
	"+#% to maximum block chance":                                                     {"BlockLimit", modifier.Base, 1},
	"maximum block chance is #%":                                                      {"BlockLimitOverride", modifier.Base, 1},
	"you take #% of damage from blocked hits":                                         {"BlockedDamage", modifier.Base, 1},
	"gain #% base chance to block from equipped shield instead of the shield's value": {"ShieldBlockOverride", modifier.Base, 1},
	"recover # life when you block":                                                   {"LifeOnBlock", modifier.Base, 1},
	"# life gained when you block":                                                    {"LifeOnBlock", modifier.Base, 1},
	"# mana gained when you block":                                                    {"ManaOnBlock", modifier.Base, 1},
	"gain # energy shield when you block":                                             {"EnergyShieldOnBlock", modifier.Base, 1},
	"#% of damage taken bypasses energy shield":                                       {"ShieldBypass", modifier.Base, 1},
	"#% of damage is taken from mana before life":                                     {"ManaBeforeLife", modifier.Base, 1},
	"#% of elemental damage is taken from mana before life":                           {"ManaBeforeLife.elemental", modifier.Base, 1},
	"#% less elemental damage taken":                                                  {"DamageTaken.elemental", modifier.More, -1},
	"#% of physical damage taken as fire damage":                                      {"PhysicalAsFire", modifier.Base, 1},
	"#% of physical damage taken as cold damage":                                      {"PhysicalAsCold", modifier.Base, 1},
	"#% of physical damage taken as lightning damage":                                 {"PhysicalAsLightning", modifier.Base, 1},
	"#% of physical damage taken as chaos damage":                                     {"PhysicalAsChaos", modifier.Base, 1},
	"#% of lightning damage taken as fire damage":                                     {"LightningAsFire", modifier.Base, 1},
	"#% of cold damage taken as fire damage":                                          {"ColdAsFire", modifier.Base, 1},
	"gain deflection rating equal to #% of evasion rating":                            {"DeflectionFromEvasion", modifier.Base, 1},
	"gain deflection rating equal to #% of armour":                                    {"DeflectionFromArmour", modifier.Base, 1},
	"gain #% of evasion rating as extra armour":                                       {"ArmourFromEvasion", modifier.Base, 1},
	"#% increased deflection rating":                                                  {"Deflection", modifier.Increase, 1},
	"prevent +#% of damage from deflected hits":                                       {"DeflectedPrevention", modifier.Base, 1},
	"#% reduced penalty to accuracy rating at range":                                  {"RangePenalty", modifier.Increase, -1},
	"#% increased penalty to accuracy rating at range":                                {"RangePenalty", modifier.Increase, 1},
	"maximum chance to evade is #%":                                                   {"EvadeCap", modifier.Base, 1},
	"maximum physical damage reduction is #%":                                         {"PhysicalCap", modifier.Base, 1},
	"defend with #% of armour":                                                        {"DefendArmourPct", modifier.Base, 1},
	"#% reduced armour, evasion and energy shield":                                    {"Armour Evasion EnergyShield", modifier.Increase, -1},
	"#% reduced maximum energy shield":                                                {"EnergyShield", modifier.Increase, -1},
	"+#% of armour also applies to elemental damage":                                  {"ElementalArmour", modifier.Base, 1},
	"#% of armour also applies to elemental damage":                                   {"ElementalArmour", modifier.Base, 1},
	"+#% of armour also applies to fire damage":                                       {"FireArmour", modifier.Base, 1},
	"+#% of armour also applies to cold damage":                                       {"ColdArmour", modifier.Base, 1},
	"+#% of armour also applies to lightning damage":                                  {"LightningArmour", modifier.Base, 1},
}

func protectionLine(line, source string) modifier.List {
	var mods modifier.List
	for _, m := range fixedProtection[line] {
		mods.Add(m.stat, m.kind, m.value, source)
	}
	if len(mods) > 0 {
		return mods
	}
	pos := protectionNumber.FindStringIndex(line)
	if pos == nil {
		return mods
	}
	key := line[:pos[0]] + "#" + line[pos[1]:]
	rule, ok := protectionRules[key]
	if !ok {
		return nil
	}
	value, _ := strconv.ParseFloat(line[pos[0]:pos[1]], 64)
	for _, stat := range strings.Fields(rule.stats) {
		mods.Add(stat, rule.kind, rule.sign*value, source)
	}
	return mods
}
