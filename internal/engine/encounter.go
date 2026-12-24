package engine

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type encounterField struct{ key, name, kind string }

var encounterFields = []encounterField{
	{"heraldShatters", "Вестник льда · взрывов от раскалывания атакой по соседней цели за бой", "integer"},
	{"heraldShockedKills", "Вестник грома · убийств атакой под шоком за бой", "integer"},
	{"heraldFollowUps", "Вестник грома · попаданий атак в пределах действия бурь за бой", "integer"},
	{"cullableNearby", "Других целей для добивания в радиусе рывка", "integer"},
	{"enemyKnockedBack", "Цель отброшена предыдущим ударом", "check"},
	{"remnantAge", "Время с появления остатка, с", "float"},
	{"remnantsCreated", "Исходное число созданных остатков", "integer"},
	{"corpsesUsed", "Попыток поглощения трупа", "integer"},
	{"objectUses", "Применений объекта до исчезновения", "integer"},
	{"baseCrystalLife", "Базовое здоровье кристалла льда", "float"},
	{"shocksInflicted", "Число наложенных шоков", "integer"},
	{"damageDuringSoak", "Получено урона за время поглощения", "float"},
	{"secondsSinceStun", "Прошло с оглушения персонажа, с", "float"},
	{"hasFireInfusion", "Есть огненное насыщение", "check"},
	{"hasColdInfusion", "Есть ледяное насыщение", "check"},
	{"hasLightningInfusion", "Есть насыщение молнией", "check"},
	{"shotAngle", "Угол отклонения выстрела от указателя, градусы", "float"},
	{"aimSeconds", "Время прицеливания, с", "float"},
	{"piercedIgnited", "Снаряд уже пронзил подожжённую цель", "check"},
	{"forkedFrozen", "Снаряд разделился на замороженной цели", "check"},
	{"consumedAilment", "При наложении эффекта поглощено состояние", "check"},
	{"incisionsConsumed", "Надрезов поглощено недавно", "integer"},
	{"matchingCommands", "Разных приказов за последние 8 с", "integer"},
	{"recentIceCrystalLife", "Сумма здоровья недавно разбитых кристаллов льда", "float"},
	{"crystalAgeSeconds", "Время после разрушения кристаллов, с", "float"},
	{"baseKnockbackMetres", "Базовое расстояние отбрасывания, м", "float"},
	{"baseSlowPct", "Базовое замедление цели, %", "float"},
	{"baseGroundSeconds", "Базовая длительность поверхности, с", "float"},
	{"groundAge", "Возраст поверхности, с", "float"},
	{"baseGroundRadius", "Радиус поверхности, м", "float"},
	{"baseTotemLife", "Базовое здоровье тотема", "float"},
	{"baseTotemResist", "Базовое сопротивление тотема стихиям, %", "float"},
	{"baseTotemPlacement", "Время установки тотема, с", "float"},
	{"boundMinionLife", "Доступное здоровье ближайшего приспешника перед применением", "float"},
	{"nearbyCorpses", "Трупов в радиусе поглощения при применении", "integer"},
	{"thrownFire", "Огненный урон брошенного оружия", "float"},
	{"thrownCold", "Урон холодом брошенного оружия", "float"},
	{"thrownLightning", "Урон молнией брошенного оружия", "float"},
	{"killBlood", "Убитый враг на кровавой земле", "check"},
	{"killByTotem", "Убийство совершил тотем ближнего боя", "check"},
	{"hasDamagingAilment", "Персонаж уже получает урон от состояния", "check"},
	{"infusionUsed", "Потрачено стихийное насыщение", "check"},
	{"meleeTotem", "Тотем использует атаки ближнего боя", "check"},
	{"usingBanner", "Знамя установлено", "check"},
	{"markedConsumed", "Метка поглощена", "check"},
	{"deflectedHit", "Рассматриваемый удар отражён", "check"},
	{"triggeredStun", "Удар тяжело оглушает цель", "check"},
	{"isBlocked", "Рассматриваемый удар заблокирован", "check"},
	{"flagCharmed", "У оберега недостаточно зарядов", "check"},
	{"usesThrownWeapon", "Атака использует брошенное оружие", "check"},
	{"ownBloodGround", "Враг на вашей кровавой земле", "check"},
	{"onCycloneBloodGround", "Герой поддерживает Вихрь на кровавой земле", "check"},
	{"initialBloodstoneLances", "Кровавых копий на цели до начала боя", "integer"},
	{"shatteringMinLances", "Минимум кровавых копий для применения Разбивающей злобы", "integer"},
	{"cycloneGroundElement", "Стихия земли для Вихря (1 — огонь, 2 — холод, 3 — молния)", "integer"},
	{"squallElement", "Стихия земли или поглощённого вихря для Идеального шквала (1 — огонь, 2 — холод, 3 — молния)", "integer"},
	{"sacrificialFlames", "Жертвенное пламя перед применением Адского шага", "integer"},
	{"toxinsOnBurningGround", "Облако Высвобождения токсинов появляется на горящей земле", "check"},
	{"batwingContact", "Время нахождения цели в буре Летучего морока, с", "float"},
	{"inBatwingStorm", "Персонаж находится в буре Летучего морока", "check"},
	{"nearBanner", "Персонаж в области действия знамени", "check"},
	{"markedNearby", "Враг рядом с отмеченной целью", "check"},
	{"honourbound", "Начало действия эффекта чести", "check"},
	{"lowCompanion", "У спутника мало здоровья", "check"},
	{"usingBasicJewel", "В филактерии обычный неуникальный самоцвет", "check"},
	{"onBloodStance", "Переход в кровавую стойку", "check"},
	{"onSandStance", "Переход в песчаную стойку", "check"},
	{"usingOwl", "Использовано перо совы", "check"},
	{"usingWisp", "Завершён яркий натиск", "check"},
	{"rareStun", "Тяжёлое оглушение редкого или уникального врага", "check"},
	{"enemyMaxLife", "Максимум здоровья противника", "integer"},
	{"killLife", "Максимум здоровья убитого врага", "integer"},
	{"enemyRegen", "Базовое восстановление здоровья врага за секунду", "integer"},
	{"nearRareCount", "Редких или уникальных врагов рядом", "integer"},
	{"incomingDot", "Базовый входящий периодический урон в секунду", "integer"},
	{"incomingBleed", "Потеря здоровья от осквернённой крови", "integer"},
	{"incomingBreak", "Базовое разрушение брони ударом", "integer"},
	{"receivedSlow", "Базовое замедление персонажа, %", "integer"},
	{"minionTakesPhysical", "Серия физических ударов по каждому призванному существу", "check"},
	{"minionTakesLightning", "Серия ударов молнией по каждому призванному существу", "check"},
	{"minionTakesFire", "Серия огненных ударов по каждому призванному существу", "check"},
	{"minionTakesCold", "Серия ударов холодом по каждому призванному существу", "check"},
	{"forkingProjectile", "Снаряды разветвляются", "check"},
	{"manaSpentTowardArchon", "Расход маны для следующего архонта к началу боя", "float"},
	{"incomingMelee", "Входящие попадания от атак ближнего боя", "check"},
	{"enemyHeavyStunThreshold", "Порог тяжёлого оглушения противника", "float"},
	{"incomingFreeze", "Заморозка в начале боя", "check"},
	{"incomingElectrocute", "Электризация в начале боя", "check"},
	{"incomingLightStun", "Лёгкое оглушение в начале боя", "check"},
	{"incomingIgnite", "Поджог в начале боя", "check"},
	{"incomingBleeding", "Кровотечение в начале боя", "check"},
	{"incomingPoison", "Отравление в начале боя", "check"},
	{"enemyRecharge", "Восстановление щита цели в секунду", "float"},
	{"enemyLifeLeech", "Похищение здоровья целью за бой", "float"},
	{"enemyCritChance", "Базовый шанс критического удара врага, %", "float"},
	{"pinSeconds", "Время пригвождения цели, с", "float"},
	{"enemyActionsPerSecond", "Действия цели в секунду", "float"},
	{"bloodLossOnKill", "Потеря крови убитой целью", "float"},
	{"incomingDuration", "Базовая длительность входящего состояния, с", "float"},
	{"blockStun", "Время восстановления после блока, с", "float"},
	{"knockbackMetres", "Базовая дистанция отбрасывания, м", "float"},
	{"baseMeleeRange", "Дальность удара, м", "float"},
	{"baseParryRange", "Дальность парирования, м", "float"},
	{"blockPenalty", "Штраф к скорости при блоке, %", "float"},
	{"stunDecay", "Базовое снижение накопленного оглушения в секунду", "float"},
	{"sprintBeforeCombat", "Длительность спринта перед остановкой в начале боя, с", "float"},
	{"sprintBonus", "Бонус скорости бега, %", "float"},
	{"stunGain", "Накопление оглушения от входящего удара", "float"},
	{"minionLifeBase", "Базовое здоровье приспешника", "float"},
	{"minionEvasionBase", "Базовое уклонение приспешника", "float"},
	{"minionReviveSeconds", "Время возрождения приспешника, с", "float"},
	{"minionCooldownSeconds", "Время перезарядки действия приспешника, с", "float"},
	{"minionHitSize", "Размер удара по приспешнику", "float"},
	{"minionHitsRate", "Число попаданий приспешника в секунду", "float"},
	{"minionSpecialDamage", "Базовый урон особой атаки приспешника", "float"},
	{"baseShockEffect", "Базовая сила шока, %", "float"},
	{"baseCommandDamage", "Базовый урон приказа", "float"},
	{"baseCompanionLife", "Базовое здоровье спутника", "float"},
	{"baseCompanionDamage", "Базовый урон спутника", "float"},
	{"sandDistance", "Дальность полёта диска, м", "float"},
	{"groundRadius", "Базовый радиус поверхности, м", "float"},
	{"baseImmobilisation", "Базовое накопление обездвиживания", "float"},
	{"hazardSlow", "Величина замедления от ловушки, %", "float"},
	{"baseDazeSeconds", "Длительность ошеломления, с", "float"},
	{"baseCurseDelay", "Задержка проклятия, с", "float"},
	{"baseCurseDuration", "Базовая длительность проклятия, с", "float"},
	{"baseCurseMagnitude", "Базовая величина проклятия, %", "float"},
	{"baseBannerMagnitude", "Базовая величина ауры знамени", "float"},
	{"baseBannerDuration", "Базовая длительность знамени, с", "float"},
	{"baseBannerCost", "Требование славы для знамени", "float"},
	{"baseOfferingLife", "Базовое здоровье подношения", "float"},
	{"baseOfferingEffect", "Сила подношения", "float"},
	{"baseIceLife", "Базовое здоровье ледяного кристалла", "float"},
	{"baseTotemRange", "Дальность размещения тотема, м", "float"},
	{"baseTotemSpeed", "Скорость действий тотема, % базовой", "float"},
	{"totemAge", "Секунд с установки тотема", "float"},
	{"basePuppetDuration", "Длительность заряда кукловода, с", "float"},
	{"baseBloodDot", "Базовый урон кровавой земли в секунду", "float"},
	{"baseThorns", "Базовый физический урон шипов", "float"},
	{"baseInfusion", "Базовый запас насыщения", "float"},
	{"basePhylacteryBonus", "Величина свойства самоцвета в филактерии", "float"},
	{"baseProjectileCount", "Базовое количество снарядов", "float"},
	{"baseLimit", "Базовый предел объектов выбранного умения", "float"},
	{"baseBladeLimit", "Базовый предел воткнутых клинков", "float"},
	{"baseInfusionLimit", "Базовый предел стихийных насыщений", "float"},
	{"basePuppetLimit", "Базовый предел зарядов кукловода", "float"},
	{"baseTotemLimit", "Базовый предел тотемов", "float"},
	{"baseTempestDurability", "Прочность бури", "float"},
	{"baseCorpseCount", "Трупов в области присутствия", "float"},
	{"baseDefiler", "Текущие заряды осквернения", "float"},
	{"baseBloodSeconds", "Секунд на кровавой земле", "float"},
	{"baseChannelSeconds", "Продолжительность поддержания, с", "float"},
	{"baseSpentMana", "За бой потрачено маны", "float"},
	{"baseWard", "Щит от чар перед ударом", "float"},
	{"baseDarkness", "Начальная тьма", "float"},
	{"remnantsNearby", "Обломков в области присутствия", "float"},
	{"shadeDistance", "Расстояние от цели до тени, м", "float"},
	{"enemyCritBonus", "Бонус критического удара врага, %", "float"},
	{"baseCommands", "Приказов за бой", "float"},
	{"baseCritHits", "Критических ударов за бой", "float"},
	{"baseBoostHits", "Попаданий усиленных умений", "float"},
	{"baseHits", "Попаданий в рассматриваемой серии", "float"},
	{"incomingHits", "Получено попаданий за бой", "integer"},
	{"warcryUses", "Кличей за бой", "integer"},
	{"baseKills", "Убито врагов за бой", "float"},
	{"basePowerKills", "Суммарная мощь убитых врагов", "float"},
	{"baseInfusions", "Собрано стихийных насыщений", "float"},
	{"baseShocks", "Поглощено шоков", "float"},
	{"baseGlory", "Базовая генерация славы союзников", "float"},
	{"baseStanceTime", "Время с начала стойки, с", "float"},
	{"baseCombo", "Текущее комбо", "float"},
	{"comboOther", "Очки комбо из другого набора", "float"},
	{"enemyMagic", "Магический противник", "check"},
	{"enemyCurrentLife", "Здоровье цели перед попаданием", "integer"},
	{"criticalWeakness", "Зарядов критической уязвимости", "integer"},
	{"baseChains", "Базовое число переходов цепи", "integer"},
	{"baseBranches", "Базовое число ответвлений", "integer"},
	{"tempestBreaks", "Бурь уничтожено снарядами", "integer"},
	{"minionBaseResist", "Базовое сопротивление приспешника стихиям, %", "integer"},
	{"companionStrength", "Базовая сила спутника", "integer"},
	{"stagAngle", "Отклонение цели от направления прыжка, °", "float"},
	{"slamUses", "Мощных ударов в серии", "integer"},
	{"stunElapsed", "Секунд с тяжёлого оглушения", "float"},
	{"warcryEnemies", "Врагов в области клича", "integer"},
	{"plantsNearby", "Растений рядом", "integer"},
	{"existingWisps", "Огоньков перед натиском", "integer"},
	{"eruptionHits", "Попаданий извержения магмы", "integer"},
	{"physicalHitsTaken", "Получено физических ударов", "integer"},
	{"companionKills", "Убийств спутником", "integer"},
	{"nearIgniteSeconds", "Время рядом с горящим врагом, с", "float"},
	{"spreadDistance", "До горящего врага, м", "float"},
	{"coldRemnants", "Обломки холода", "integer"},
	{"lightningRemnants", "Обломки молнии", "integer"},
	{"fireRemnants", "Обломки огня", "integer"},
	{"boostedUses", "Применено усиленных умений", "integer"},
	{"conduitUses", "Применений проводника", "integer"},
	{"brinerotArcs", "Базовые применения Цепи Бринеротов", "integer"},
	{"strikesInConduit", "Ударов в области проводника", "integer"},
	{"travelDamage", "Узлы без заданной характеристики для урона", "integer"},
	{"travelDefence", "Узлы без заданной характеристики для защиты", "integer"},
	{"travelCost", "Узлы без заданной характеристики для снижения затрат", "integer"},
	{"artilleryAura", "Аура артиллерийской баллисты", "check"},
	{"siegeAura", "Аура осадной баллисты", "check"},
	{"mortarAura", "Аура мортиры", "check"},
	{"shockwaveAura", "Аура тотема ударной волны", "check"},
	{"warriorAura", "Аура тотема воина предков", "check"},
	{"effigyAura", "Аура тёмного идола", "check"},
	{"intimidated", "Противник запуган усиленным умением", "check"},
	{"ravenous", "Цель под действием ненасытности", "check"},
	{"soaringGround", "Персонаж на парящей земле", "check"},
	{"companionLife", "Текущее здоровье спутника", "integer"},
	{"jaggedGround", "Враг на созданной вами зазубренной земле", "check"},
	{"ambushing", "Умение применяется из засады", "check"},
	{"reloadedRecently", "Недавно перезаряжен самострел", "check"},
	{"echoed", "Повтор чар", "check"},
	{"usedGloryLastTwenty", "Использовано умение со славой за 20 с", "check"},
	{"undeadCritRecently", "Нежить нанесла критический удар за 4 с", "check"},
	{"usedLifeLastEight", "Флакон здоровья использован за 8 с", "check"},
	{"lateCurse", "Прошла половина длительности проклятия", "check"},
	{"rolling", "Персонаж совершает перекат", "check"},
	{"recentFragment", "Недавно сработал осколок", "check"},
	{"defiler", "Доступен заряд осквернения", "check"},
	{"necroticTarget", "Враг поражён некротическим ядом", "check"},
	{"maxSatiated", "Достигнут предел насыщения", "check"},
	{"shockedGround", "Враг на заряженной земле", "check"},
	{"gainedRageRecently", "Недавно получена ярость", "check"},
	{"consumedHeat", "Умение потратило жар", "check"},
	{"bearNearby", "Рядом дух медведя", "check"},
	{"hitOnLow", "Получен удар при низком здоровье за 8 с", "check"},
	{"fireRecently", "За последние 4 с получен удар огнём", "check"},
	{"coldRecently", "За последние 4 с получен удар холодом", "check"},
	{"lightningRecently", "За последние 4 с получен удар молнией", "check"},
	{"justEntered", "Враг без иссушения вошёл в область присутствия", "check"},
	{"overgrown", "Тотем ближнего боя зарос", "check"},
	{"newDot", "Периодический урон начался менее секунды назад", "check"},
	{"forged", "Потрачен эффект ковки", "check"},
	{"warcryActive", "Враг под действием клича", "check"},
	{"totemNearby", "Персонаж в области действия тотема", "check"},
	{"pierceCount", "Уже пробито целей", "integer"},
	{"spellsEchoedRecently", "Повторений чар за последние 4 с", "integer"},
	{"spellsEight", "Разных чар за 8 с", "integer"},
	{"receivedHits", "Получено ударов за 4 с", "integer"},
	{"ignitionsEight", "Подожжено врагов за 8 с", "integer"},
	{"pinsEight", "Пригвождено врагов за 8 с", "integer"},
	{"warcryTypes", "Разных кличей за 4 с", "integer"},
	{"castTypes", "Разных немгновенных чар за 8 с", "integer"},
	{"fuseSeconds", "Базовое время детонации осколка, с", "float"},
	{"extractedEight", "Извлечено проколов за 8 с", "integer"},
	{"nearMinions", "Приспешников поблизости", "integer"},
	{"recentKills", "Убито за 4 с", "integer"},
	{"stagLeaps", "Прыжков оленя", "integer"},
	{"selfCurses", "Проклятий на персонаже", "integer"},
	{"necroticPoisons", "Некротических ядов на цели", "integer"},
	{"ammoTypes", "Типов боеприпасов за 10 с", "integer"},
	{"minionTypes", "Видов постоянных приспешников рядом", "integer"},
	{"warcryCount", "Кличей за 4 с", "integer"},
	{"grenadeTypes", "Разных гранат за 8 с", "integer"},
	{"poisonCount", "Наложено ядов за 4 с", "integer"},
	{"enemyImpales", "Проколов на цели", "integer"},
	{"ignitedSeconds", "Суммарно секунд поджога цели", "integer"},
	{"frozenEight", "Заморожено врагов за 8 с", "integer"},
	{"nearBlades", "Клинков в области присутствия", "integer"},
	{"nearTotems", "Тотемов в области присутствия", "integer"},
	{"attackTypes", "Разных немгновенных атак за 8 с", "integer"},
	{"recentHits", "Попаданий по врагу за 4 с", "integer"},
	{"armedSeconds", "Полных секунд с момента взведения", "integer"},
	{"culledPower", "Мощь цели для подношения", "integer"},
	{"trainingStacks", "Зарядов огненной тренировки", "integer"},
	{"warcryPower", "Мощь в области клича", "integer"},
	{"rageSpent", "Потрачено ярости за 4 с", "integer"},
	{"rareInPresence", "Редкий или уникальный враг в области присутствия", "check"},
	{"noEnemyWithinThree", "Нет врагов в радиусе 3 м", "check"},
	{"ancestralBoost", "Атака усилена предками", "check"},
	{"boostedSkill", "Умение усилено", "check"},
	{"usedReadied", "Умение применено из стойки готовности", "check"},
	{"heavyStunnedRecently", "Персонаж недавно был тяжело оглушён", "check"},
	{"lifeFlaskEmpty", "Не осталось применений флакона здоровья", "check"},
	{"onCursedGround", "Персонаж на проклятой земле", "check"},
	{"leechingMana", "Активно похищение маны", "check"},
	{"cursedRecently", "Недавно наложено проклятие", "check"},
	{"frozenRecently", "Персонаж заморозил цель за последние 8 с", "check"},
	{"culledRecently", "Персонаж недавно добил противника", "check"},
	{"chilledSeconds", "Сколько секунд цель была охлаждена персонажем", "float"},
	{"recentLightningDamage", "Урон молнией от попаданий за 4 с", "float"},
	{"leechingLife", "Активно похищение здоровья", "check"},
	{"enemyExposed", "На цели действует восприимчивость", "check"},
	{"enemyConstruct", "Цель относится к конструкциям", "check"},
	{"enemyBeast", "Цель относится к зверям", "check"},
	{"enemySlowed", "Цель замедлена", "check"},
	{"placedTotemRecently", "Недавно установлен тотем", "check"},
	{"enemyMarked", "На цели есть метка", "check"},
	{"enemyInPresence", "Цель в области присутствия", "check"},
	{"archon", "Действует усиление архонта", "check"},
	{"fiveBlades", "В области присутствия не менее пяти погребённых клинков", "check"},
	{"twoOfferings", "Действуют два разных подношения", "check"},
	{"lowMana", "Мана на низком уровне", "check"},
	{"consumedFrenzy", "Умение потратило заряд ярости", "check"},
	{"companionsOnly", "Все активные приспешники являются спутниками", "check"},
	{"chilled", "Персонаж охлаждён", "check"},
	{"lifeFlaskLastTen", "За последние 10 с использован флакон здоровья", "check"},
	{"killedBleedingRecently", "Недавно убит враг с кровотечением", "check"},
	{"usedMarkRecently", "Недавно использована метка", "check"},
	{"usingCharm", "Действует оберег", "check"},
	{"meleeHitRecently", "Недавно нанесён удар атакой ближнего боя", "check"},
	{"lowEnergyShield", "Энергетический щит на низком уровне", "check"},
	{"onBurningGround", "Персонаж на горящей земле", "check"},
	{"onChilledGround", "Персонаж на охлаждённой земле", "check"},
	{"onShockedGround", "Персонаж на электризованной земле", "check"},
	{"castRecently", "Недавно сотворены чары", "check"},
	{"attackedRecently", "Недавно проведена атака", "check"},
	{"enemyParried", "Цель парирована перед первой атакой", "check"},
	{"parriedRecently", "Недавно выполнено успешное парирование", "check"},

	{"enemyLevel", "Уровень противника (1–100)", "integer"},
	{"enemyEvasion", "Уклонение противника до ослепления", "float"},
	{"enemyAccuracy", "Меткость противника до ослепления", "float"},
	{"enemyDistance", "Расстояние от источника удара до цели, м", "float"},
	{"physicalHit", "Физический урон удара до защиты", "float"},
	{"fireHit", "Урон удара огнём до защиты", "float"},
	{"coldHit", "Урон удара холодом до защиты", "float"},
	{"lightningHit", "Урон удара молнией до защиты", "float"},
	{"chaosHit", "Урон удара хаосом до защиты", "float"},
	{"unblockable", "Удар нельзя заблокировать", "check"},
	{"allyBaseCasts", "Сотворений в секунду у союзника до усиления", "float"},
	{"baseArchonRecovery", "Исходное время восстановления архонта, с", "float"},
	{"rageLossDelay", "Исходная задержка потери ярости, с", "float"},
	{"bleedOnSelfDps", "Входящий урон кровотечения в секунду", "float"},
	{"nonDamagingOnSelf", "Исходная величина входящего неповреждающего состояния, %", "float"},
	{"stealthShieldDelay", "Оставшаяся задержка перезарядки щита при входе в скрытность, с", "float"},
	{"minionElementalHit", "Стихийный урон удара приспешника до усилений", "float"},
	{"manaFlaskCharges", "Зарядов флакона маны перед восстановлением", "float"},
	{"lowManaAtFlask", "Мало маны при использовании флакона маны", "check"},
	{"bothChampions", "Одновременно получены оба усиления чемпионов", "check"},
	{"shocked", "Персонаж под действием шока", "check"},
	{"darknessSpentEight", "Потрачено мрака за последние 8 секунд", "integer"},
	{"glorySkillsSix", "Применений умений со славой за последние 6 секунд", "integer"},
	{"frozen", "Персонаж заморожен", "check"},
	{"stunned", "Персонаж оглушён", "check"},
	{"ignited", "Персонаж подожжён", "check"},
	{"blockedRecently", "Недавно заблокирован удар умением блока", "check"},
	{"manaFlaskUsed", "За последние 8 с использован флакон маны", "check"},
	{"evadeChance", "Итоговая вероятность уклонения, %", "float"},
	{"twoHandStunRecently", "Недавно оглушили врага двуручным оружием ближнего боя", "check"},
	{"stunnedEnemyRecently", "Недавно оглушили врага", "check"},
	{"triggeredRecently", "Недавно сработало умение", "check"},
	{"damagingAilment", "Персонаж под действием наносящего урон состояния", "check"},
	{"animalRecently", "Недавно приняли облик животного", "check"},
	{"buriedBlade", "В зоне присутствия находится погребённый клинок", "check"},
	{"bleedConsumedRecently", "Недавно поглотили кровотечение", "check"},
	{"powerSpentLastEight", "За последние 8 с израсходован заряд энергии", "check"},
	{"implantedAttribute", "Вживлённые камни — 1 сила, 2 ловкость, 3 интеллект", "integer"},
	{"shiftDuration", "Время в другом облике перед возвратом в человеческий, с", "float"},
	{"humanElapsed", "Секунд после возврата в человеческий облик", "float"},
	{"blocksLastTen", "Блоков за последние 10 с", "integer"},
	{"moving", "Персонаж движется", "check"},
	{"rolledRecently", "Персонаж недавно совершил перекат", "check"},
	{"enduranceSpent", "За последние 8 с потрачен заряд выносливости", "check"},
	{"shieldRechargeStarted", "За последние 2 с началась перезарядка щита", "check"},
	{"lowLife", "Здоровье персонажа на низком уровне", "check"},
	{"killedRecently", "Недавно убит противник", "check"},
	{"pinnedRecently", "Недавно обездвижен противник", "check"},
	{"meleeHitLastEight", "За последние 8 с нанесён удар в ближнем бою", "check"},
	{"projectileHitLastEight", "За последние 8 с нанесён удар снарядом атаки", "check"},
	{"stunnedRecently", "Персонаж недавно был оглушён", "check"},
	{"notFullLife", "Здоровье персонажа неполное", "check"},
	{"enemyBrokenArmour", "Броня противника полностью разрушена", "check"},
	{"sprinting", "Персонаж бежит спринтом", "check"},
	{"surrounded", "Персонаж окружён", "check"},
	{"shapeshifted", "Персонаж в форме зверя", "check"},
	{"leeching", "Персонаж похищает ресурс", "check"},
	{"channelling", "Персонаж поддерживает умение", "check"},
	{"companionNearby", "Спутник в присутствии персонажа", "check"},
	{"minionsInPresence", "Приспешники находятся в области действия Нечестивой мощи героя", "check"},
	{"unholyMight", "Активна Нечестивая мощь (+30% урона хаосом от исходного урона)", "check"},
	{"breachLevel", "Уровень умения «Проход в Разлом» для огней Чаюлы (1–40)", "integer"},
	{"purpleFlames", "Активные фиолетовые огни Чаюлы (0–10)", "integer"},
	{"demonFormLevel", "Уровень активной Формы демона (0 — отключена, 1–40)", "integer"},
	{"demonflame", "Заряды Демонического пламени (обычно до 10)", "integer"},
	{"hasTotem", "Есть активный тотем", "check"},
	{"hasEnergyShield", "У персонажа остался энергетический щит", "check"},
	{"fullEnergyShield", "Энергетический щит полон", "check"},
	{"stolenCold", "Похищенное свойство редкого врага · дополнительный урон холодом", "check"},
	{"stolenFire", "Похищенное свойство редкого врага · дополнительный урон огнём", "check"},
	{"stolenLightning", "Похищенное свойство редкого врага · дополнительный урон молнией", "check"},
	{"stolenChaos", "Похищенное свойство редкого врага · дополнительный урон хаосом", "check"},
	{"enemyLowLife", "У цели осталось не более 35% здоровья", "check"},
	{"critRecently", "Недавний критический удар", "check"},
	{"parriedMelee", "Перед боем парирован удар ближнего боя", "check"},
	{"parriedProjectile", "Перед боем парирован снаряд", "check"},
	{"remnantDistancePct", "Расстояние до сгустков в процентах от базовой дальности подбора", "float"},
	{"collectLifeRemnants", "Сразу подбирать сгустки жизни", "check"},
	{"powerGainedRecently", "Недавно получен заряд энергии", "check"},
	{"flaskUsed", "За последние 8 с использован флакон", "check"},
	{"lifeFlaskUsed", "За последние 8 с использован флакон здоровья", "check"},
	{"corpseConsumedRecently", "Недавно поглощён труп", "check"},
	{"humanRecently", "Недавно принят человеческий облик", "check"},
	{"ignitedRecently", "Недавно подожгли врага", "check"},
	{"chilledRecently", "Недавно охладили врага", "check"},
	{"enemyMaimed", "Противник искалечен", "check"},
	{"enemyStunned", "Противник оглушён", "check"},
	{"leftPresence", "Цель недавно вышла из области присутствия", "check"},
	{"stunCount", "Сколько раз персонаж был недавно оглушён", "integer"},
	{"enemiesWithinTwo", "Враги в радиусе 2 м", "integer"},
	{"blindedInPresence", "Ослеплённые враги в присутствии героя", "integer"},
	{"empoweredAttack", "Атака усилена", "check"},
	{"openingBlow", "Удар считается начальным", "check"},
	{"sandDiskPhysical", "Физический урон попадания песчаного диска до защиты цели", "float"},
	{"sandDiskCount", "Попадания песчаных дисков в серии", "integer"},
	{"sandDiskInterval", "Интервал между попаданиями песчаных дисков, с", "float"},
	{"defensiveStyle", "Защитный стиль (1 — отсрочка, 2 — переполнение, 3 — отклонение)", "integer"},
	{"deflectedRecently", "Недавно отклонил удар", "check"},
	{"chaosWeave", "Нити хаоса (1 — поджог, 2 — заморозка, 3 — шок, 4 — случайная смена)", "integer"},
	{"expressionLevel", "Уровень Стихийного выражения (1–40)", "integer"},
	{"elementalStormLevel", "Уровень дарованной Стихийной бури (1–40)", "integer"},
	{"cascadeOverlap", "Попадания дополнительных толчков по цели (0–3)", "integer"},
	{"readyStanceRecently", "Недавно использовано умение из стойки готовности", "check"},
	{"currentRage", "Текущая ярость", "integer"},
	{"enemyElectrocuted", "Враг наэлектризован", "check"},
	{"enemyBloodBoils", "Враг под действием кипения крови", "check"},
	{"openWeakness", "У врага открыта уязвимость", "check"},
	{"tailwindStacks", "Заряды Попутного ветра перед действием (0–10)", "integer"},
	{"sandsPhase", "Фаза Песков времени, с (0–20)", "float"},
	{"minionCritRecently", "Приспешники недавно нанесли критический удар", "check"},
	{"enemyCursedByYou", "Цель проклята персонажем", "check"},
	{"corpseLife", "Здоровье трупа для взрыва", "float"},
	{"enemyDemon", "Цель относится к демонам", "check"},
	{"concentrationPct", "Оставшаяся концентрация врага, %", "float"},
	{"spentCombo", "Потрачено очков комбо", "integer"},
	{"initialTotemLife", "Остаток здоровья ближайшего тотема", "float"},
	{"idolCount", "Число установленных идолов вне редактора рун", "integer"},
	{"otherAugments", "Прочие вставки помимо рун редактора и идолов", "integer"},
	{"spentGlory", "Потрачено славы", "integer"},
	{"movedMetres", "Пройдено метров перед атакой", "float"},
	{"secondsBeforeRoll", "Время накопления перьев перед перекатом, с", "float"},
	{"summonedTotems", "Тотемов установлено за бой", "integer"},
	{"timeLostRadius", "Базовый радиус неуникального самоцвета", "float"},
	{"incomingCritical", "Входящее попадание критическое (урон уже включает бонус)", "check"},
	{"incomingRanged", "Входящий удар от дальнобойной атаки", "check"},
	{"virtuousBarrier", "Барьер добродетели активен", "check"},
	{"strengthMotes", "Частицы силы", "integer"},
	{"dexterityMotes", "Частицы ловкости", "integer"},
	{"intelligenceMotes", "Частицы интеллекта", "integer"},
	{"critLastEight", "Критический удар за последние 8 секунд", "check"},
	{"hitRecently", "Персонаж недавно получил удар", "check"},
	{"hitEnemyRecently", "Персонаж недавно попал по врагу", "check"},
	{"blinded", "Персонаж ослеплён", "check"},
	{"pinned", "Персонаж пригвождён", "check"},
	{"heavyStunned", "Персонаж тяжело оглушён", "check"},
	{"farProjectiles", "Специализация снарядов — усиление вдали (выкл. — вблизи)", "check"},
	{"deflectInStealth", "В тени — отклонять все удары (выкл. — сохранять скрытность при отклонении)", "check"},
	{chayulaQuest, "Служитель Чаюлы — открыта ветвь «Архонт Чаюлы»", "check"},
	{ritualistQuest, "Ритуалист — открыта ветвь «Служение Хозяину»", "check"},
	{"projectilesThroughGas", "Снаряды проходят через активное облако с «Токсичным осадком»", "check"},
	{"prosperoCoins", "Экипировано монет Просперо", "integer"},
	{"uniqueBossKills", "Убито уникальных боссов", "integer"},
	{"bloodLossOnKill", "Потеря крови цели при убийстве", "float"},
	{"mountainTeachings", "Уроки горы перед действием (0–30)", "integer"},
	{"lastTeachingSeconds", "Секунд с последнего получения уроков горы", "float"},
	{"immobilisedEnemy", "Только что обездвижен противник", "check"},
	{"surgeLevel", "Уровень стихийного всплеска (1–40)", "integer"},
	{"surgeHits", "Попадания всплеска у цели за атаку", "float"},
	{"uniqueTamedBeast", "Призван уникальный приручённый зверь", "check"},
	{"inStealth", "Герой в скрытности", "check"},
	{"stealthBrokenRecently", "Герой недавно вышел из скрытности", "check"},
	{"enemyBlinded", "Противник ослеплён", "check"},
	{"enemyPinned", "Противник пригвождён", "check"},
	{"enemyUndead", "Цель относится к нежити", "check"},
	{"enemyHindered", "На цель действует помеха", "check"},
	{"parrying", "Персонаж парирует удар", "check"},
	{"enemyBurning", "Цель горит", "check"},
	{"enemyHighAlert", "Цель в состоянии повышенной готовности", "check"},
	{"enemyImmobilised", "Цель обездвижена", "check"},
	{"enemyPoisoned", "Цель отравлена", "check"},
	{"enemyElementalAilment", "На цели есть стихийное состояние", "check"},
	{"impaleLastEight", "За последние 8 с извлечён прокол", "check"},
	{"damagingAilmentLastEight", "За последние 8 с наложено наносящее урон состояние", "check"},
	{"powerSpentRecently", "Недавно потрачен заряд энергии", "check"},
	{"frenzySpent", "За последние 8 с потрачен заряд ярости", "check"},
	{"minionDiedRecently", "Недавно погиб приспешник", "check"},
	{"allyNearby", "В присутствии героя есть союзник", "check"},
	{"enemyBleeding", "У противника кровотечение", "check"},
}

func isEncounterField(key string) bool {
	return slices.ContainsFunc(encounterFields, func(f encounterField) bool { return f.key == key })
}

func readField(e *native.Encounter, field encounterField, text string) bool {
	if field.kind == "check" {
		if text != "true" && text != "false" {
			return false
		}
		e.Conditions[field.key] = text == "true"
		return true
	}
	n, ok := parseNumber(text)
	if !ok || n < 0 || field.kind == "integer" && n != math.Trunc(n) {
		return false
	}
	return setEncounterNumber(e, field, n)
}

func setEncounterNumber(e *native.Encounter, field encounterField, n float64) bool {
	switch field.key {
	case "sandDiskCount":
		return n <= 1000
	case "sandDiskInterval":
		return n <= 120
	case "sandDiskPhysical":
		return n <= 1e9
	case "cascadeOverlap":
		return n <= 3
	case "chaosWeave", "defensiveStyle":
		if n < 1 || n > 4 || field.key == "defensiveStyle" && n > 3 {
			return false
		}
		e.Conditions[fmt.Sprintf("%s%d", field.key, int(n))] = true
	case "elementalStormLevel", "expressionLevel":
		return n >= 1 && n <= 40
	case "implantedAttribute":
		return n >= 1 && n <= 3
	case "enemyLevel":
		if n < 1 || n > 100 || math.Trunc(n) != n {
			return false
		}
		e.EnemyLevel = int(n)
	case "enemyAccuracy":
		e.EnemyAccuracy = &n
	case "enemyEvasion":
		e.EnemyEvasion = &n
	case "enemyDistance":
		e.Distance = n
	case "physicalHit":
		e.PhysicalHit = n
	case "fireHit":
		e.FireHit = n
	case "lightningHit":
		e.LightningHit = n
	case "coldHit":
		e.ColdHit = n
	case "chaosHit":
		e.ChaosHit = n
	case "evadeChance":
		if n > 100 {
			return false
		}
		e.EvadeChance = &n
	}
	return true
}

func (c *Calculator) encounter(m build.Model, r *calculation.Result) (native.Encounter, bool) {
	e := native.Encounter{Conditions: treeFlags(m)}
	valid := readEncounterFields(m, r, &e)
	if manual := r.Modifiers.Resolve("HitChance", nil); manual.Known {
		e.HitChance = &manual.Base
	}
	e.Conditions.Expand()
	setWeaponConditions(e.Conditions, c.held(m, "Weapon 1"))
	off := native.Conditions{}
	second := c.held(m, "Weapon 2")
	setWeaponConditions(off, second)
	e.Conditions["holdingShield"] = !second.unverified && strings.Contains(second.definition.ID, "/Shields/")
	e.Conditions["withinThreeMetres"] = e.Distance <= 3
	e.Conditions["withinTwoMetres"] = e.Distance <= 2
	e.Conditions["dualWielding"] = e.Conditions["oneHanded"] && off["oneHanded"]
	e.Conditions["martialWeapon"] = e.Conditions["meleeWeapon"] || e.Conditions["bow"] || e.Conditions["crossbow"] || off["meleeWeapon"]
	initialConditions(m, e.Conditions)
	e.AddConditions(&r.Modifiers)
	return e, valid
}

func readEncounterFields(m build.Model, r *calculation.Result, e *native.Encounter) bool {
	valid := true
	for _, field := range encounterFields {
		value := m.Config[field.key].Value
		if value != "" && !readField(e, field, value) {
			warn(r, "config."+field.key, "Проверьте поле «"+field.name+"». Оценка боя недоступна.")
			valid = false
		}
	}
	if e.EnemyLevel == 0 && m.Config["areaLevel"].Value != "" {
		field := encounterField{key: "enemyLevel"}
		valid = readField(e, field, m.Config["areaLevel"].Value) && valid
	}
	if e.EnemyLevel == 0 && valid {
		e.EnemyLevel = profileLevel(m)
	}
	return valid
}

// Сопоставляем ID активного оружия. Само название предмета или выбранное
// умение не подтверждают, какой предмет сейчас в руке.
func setWeaponConditions(flags native.Conditions, main equipment) {
	if main.unverified || main.definition.ID == "" {
		return
	}
	id := main.definition.ID
	flags["mace"] = strings.Contains(id, "HandMaces/")
	flags["spear"] = strings.Contains(id, "/OneHandSpears/")
	flags["sword"] = strings.Contains(id, "HandSwords/")
	flags["axe"] = strings.Contains(id, "HandAxes/")
	flags["flail"] = strings.Contains(id, "/Flails/")
	flags["dagger"] = strings.Contains(id, "/Daggers/")
	flags["crossbow"] = strings.Contains(id, "/Crossbows/")
	flags["bow"] = strings.Contains(id, "/Bows/")
	flags["quarterstaff"] = strings.Contains(id, "/Staves/FourQuarterstaff")
	flags["oneHanded"] = strings.Contains(id, "/OneHandWeapons/")
	flags["twoHanded"] = strings.Contains(id, "/TwoHandWeapons/")
	flags["meleeWeapon"] = isMeleeBase(id)
	flags["oneHandedMelee"] = flags["oneHanded"] && flags["meleeWeapon"]
	flags["twoHandedMelee"] = flags["twoHanded"] && flags["meleeWeapon"]
}

func isMeleeBase(id string) bool {
	for _, token := range []string{"OneHandMaces/", "TwoHandMaces/", "/Staves/FourQuarterstaff", "/OneHandSpears/", "/Flails/", "HandSwords/", "HandAxes/", "/Daggers/", "/Claws/"} {
		if strings.Contains(id, token) {
			return true
		}
	}
	return false
}
