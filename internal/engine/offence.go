package engine

import (
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/modifier"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

type offenceField struct {
	key, name, kind string
	low, high       float64
}

var offenceFields = []offenceField{
	{"ragingTargetSpeed", "Скорость удаления цели от неистового духа, м/с", "float", 0, 100},
	{"ragingDistance", "Расстояние от места призыва неистового духа до цели, м", "float", 0, 200},
	{"ragingReplaceOldest", "Заменять старейшего неистового духа при достижении предела", "check", 0, 1},
	{"ragingMetaCastRate", "Огненных чар мета-приспешника в секунду", "float", 0, 100},
	{"ragingMetaRadius", "Радиус огненных чар мета-приспешника, м", "float", 0, 100},
	{"ragingMetaProjectileHits", "Попаданий снарядами за применение чар мета-приспешника", "integer", 0, 100},
	{"ragingAreaRadius", "Радиус огненных чар героя при отсутствии данных, м", "float", 0, 100},
	{"ragingExtraHits", "Дополнительные попадания вторичных снарядов огненных чар за применение", "integer", 0, 100},
	{"aimVortex", "Направлять выстрелы через вихри, одна копия летит к цели", "check", 0, 1},
	{"throwOffHand", "Бросать оружие из левой руки", "check", 0, 1},
	{"objectRecallSeconds", "Отозвать брошенное оружие через, с", "float", 0, 180},
	{"objectTargetDistance", "От центра взрыва брошенного оружия до цели, м", "float", 0, 200},
	{"objectProjectileGroup", "Номер группы атаки или чар для снаряда через ледяную бурю", "integer", 1, 100},
	{"mutewindCopyDistance", "Расстояние от ледяной бури до цели по пути копии, м", "float", 0, 200},
	{"objectStrikeRate", "Точечных ударов по брошенному оружию в секунду", "float", 0, 100},
	{"objectProjectileRate", "Прямых пролётов снарядов через брошенное оружие в секунду", "float", 0, 100},
	{"projectileFlightSeconds", "Время полёта снаряда до места назначения, с", "float", 0, 60},
	{"mountedTargetDistance", "Колесница — расстояние от старта до цели, м", "float", 0, 1000},
	{"mountedTurnDistance", "Колесница — расстояние до разворота, м", "float", 0, 1000},
	{"mountedAllyDistance", "Колесница — расстояние от старта до союзника, м", "float", 0, 1000},
	{"mountedObstacle", "При завершении поездки колесница сталкивается с препятствием", "check", 0, 1},
	{"flickerTargetDistance", "Расстояние от центра зоны «Потрошения» до остальных врагов, м", "float", 0, 200},
	{"kineticTargetAngle", "Отклонение цели от оси конуса «Кинетической перегрузки», °", "float", 0, 180},
	{"warcryMovementRate", "Средняя скорость движения между кличами, м/с", "float", 0, 200},
	{"warcryStartDistance", "Пройдено до первого клича, м", "float", 0, 1000},
	{"beetleCorpsesOnKill", "Враги оставляют тела для жуков при гибели", "check", 0, 1},
	{"squireLeapDistance", "Расстояние прыжка оруженосца, м", "float", 0, 25},
	{"squireDualWield", "Оруженосец с парным оружием", "check", 0, 1},
	{"djinnTargetInsideBubble", "Враг находится внутри пузыря Навиры", "check", 0, 1},
	{"djinnSlamStages", "Стадий удара Келари", "integer", 1, 4},
	{"djinnTeleports", "Число взрывных перемещений Келари", "integer", 1, 20},
	{"djinnProjectileHits", "Снарядов или рун Ружана у цели", "integer", 0, 20},
	{"commandMinionAbsent", "Приспешник недоступен для команды", "check", 0, 1},
	{"crystalFragmentMiss", "Куски льда не попадают в цель", "check", 0, 1},
	{"remnantAllies", "Союзников в присутствии при подборе остатков", "integer", 0, 100},
	{"offeringOverlaps", "Шипы подношений в области попадания повторных чар", "integer", 0, 20},
	{"furiousRemnantDelay", "Задержка подбора остатков Багрового пира, с", "float", 0, 120},
	{"outsideStandardBuff", "Герой за пределами усиления штандарта", "check", 0, 1},
	{"markedMissingLife", "Недостающее здоровье отмеченной цели", "integer", 0, 1000000000},
	{"markedPhysicalDot", "Другой физический урон по отмеченной цели в секунду", "float", 0, 1000000000},
	{"predatorAllies", "Других союзников рядом с целью метки хищника, без героя и волков", "integer", 0, 100},
	{"markDeathSeconds", "Время до гибели отмеченной цели, с", "float", 0, 120},
	{"starObservationSeconds", "Время нахождения цели под звёздами, с", "float", 0, 120},
	{"engulfedKills", "Убийства в ротации происходят на целях, поглощённых тьмой", "check", 0, 1},
	{"darkRemnantDelay", "Время до подбора осколка мрака, с", "float", 0, 60},
	{"darknessDecayPerSecond", "Потеря мрака в секунду после 30 с без получения", "float", 0, 100},
	{"mantraKills", "Убийств усиленной атакой мантры", "integer", 0, 100},
	{"echoOverlaps", "Попаданий от двойников по исходной цели", "integer", 0, 100},
	{"triskelionOverlaps", "Дополнительных областей трискелиона по цели", "integer", 0, 6},
	{"moltenShrapnelHits", "Попаданий осколками расплавленной породы", "integer", 0, 8},
	{"strikeAnvil", "Удары ближнего боя направлены в наковальню", "check", 0, 1},
	{"anvilKnockback", "Дальность отбрасывания наковальни, м", "float", 0, 50},
	{"anvilIgnited", "Наковальня подожжена", "check", 0, 1},
	{"moltenCrashDistance", "Дальность прыжка Расплавленного сокрушения, м", "float", 0, 100},
	{"coreApproachSeconds", "Время до сближения нестабильного ядра с целью, с", "float", 0, 120},
	{"fissuresInRange", "Разломов, задевающих цель при другом сотрясении", "integer", 0, 50},
	{"shockWaveOverlaps", "Дополнительных волн соседних противников по цели", "integer", 0, 30},
	{"rodChainContacts", "Возвратов молнии через громоотвод по цели", "integer", 0, 8},
	{"stormLanceHits", "Лучей детонации штормового копья по цели", "integer", 0, 16},
	{"lanceShrapnelHits", "Осколков леденящего копья по цели", "integer", 0, 50},
	{"spentFrenzyHitRate", "Попаданий с расходом заряда ярости в секунду из внешнего источника", "float", 0, 100},
	{"slamEventRate", "Ударов сотрясением в секунду из внешнего источника", "float", 0, 100},
	{"vortexPathCount", "Вихрей на пути снаряда к цели", "integer", 1, 100},
	{"vortexCopyDistance", "Расстояние от последнего вихря до цели, м", "float", 0, 200},
	{"vortexProjectileGroup", "Номер группы атаки для урона внешних снарядов через вихрь", "integer", 1, 100},
	{"vortexProjectilesPerSecond", "Внешних невозвращающихся снарядов через вихрь в секунду", "float", 0, 100},
	{"bladeOverlaps", "Клинков, задевающих цель при появлении", "integer", 0, 50},
	{"readyBladeCount", "Клинков в разломе из стойки готовности", "integer", 1, 50},
	{"buriedBladeDistance", "Расстояние от героя до клинков, м", "float", 0, 200},
	{"bladeBeamContact", "Цепная молния от клинка достигает цели", "check", 0, 1},
	{"bladeChargeDelay", "Время до зарядки клинка цепной молнией, с", "float", 0, 120},
	{"initialDeadMinions", "Погибшие скелеты в начале боя", "integer", 0, 100},
	{"wolfHowlSeconds", "Длительность усиления от воя волка азмири, с (0 — без воя)", "float", 0, 120},
	{"wolfBasicOnly", "Только обычные атаки волка азмири без рывков, укусов и воя", "check", 0, 1},
	{"wolfLeapTravel", "Дополнительное время прыжка волка, доля максимума (0 — без прыжка)", "float", 0, 1},
	{"outsidePackArea", "Цель вне крика гиен и взрывов волколаков", "check", 0, 1},
	{"companionDistance", "Расстояние от спутника до цели, м", "float", 0, 200},
	{"revivedSecondsAgo", "Сколько секунд прошло после возрождения", "float", 0, 120},
	{"spectreSpiritCost", "Резерв духа за одного привязанного призрака", "integer", 0, 10000},
	{"spectreAttackSeconds", "Время обычной физической атаки призрака, с", "float", 0, 60},
	{"beastSpiritCost", "Базовый резерв духа выбранного зверя", "integer", 0, 10000},
	{"companionAttackSeconds", "Базовое время атаки оружием компаньона, с", "float", 0, 60},
	{"companionFireDamage", "Добавленный урон огнём к атакам компаньона, средний", "float", 0, 100000},
	{"companionLightningDamage", "Добавленный урон молнией к атакам компаньона, средний", "float", 0, 100000},
	{"companionMana", "Начальная мана компаньона", "float", 0, 100000},
	{"companionManaRegen", "Восстановление маны компаньона в секунду", "float", 0, 100000},
	{"beastAttackSeconds", "Время обычной атаки приручённого зверя, с", "float", 0, 60},
	{"beastKillSeconds", "Время гибели редкого зверя, с", "float", 0, 300},
	{"rareBeast", "Цель — редкий зверь", "check", 0, 1},
	{"tamedBeast", "Зверь уже приручён", "check", 0, 1},
	{"initialUnboundFury", "Необузданная ярость в начале боя", "integer", 0, 100},
	{"snapAfterSeconds", "Первый сброс перезарядок, с", "float", 0, 120},
	{"rewindAfterSeconds", "Первое возвращение к миражу или следу, с", "float", 0, 120},
	{"jadePerSecond", "Получение нефрита в секунду без защиты", "float", 0, 100},
	{"initialJade", "Заряды нефрита в начале боя", "integer", 0, 10},
	{"tempestStaySeconds", "Время внутри Бури маны, с", "float", 0, 300},
	{"sandVortexDisks", "Дополнительные диски во время песчаного вихря", "integer", 0, 100},
	{"divineFragments", "Доступные фрагменты божественности", "integer", 0, 50},
	{"shieldChargeDistancePct", "Доля полного разгона щитом, %", "float", 0, 100},
	{"shieldDash", "Рывок вместо броска при подготовленном блоке", "check", 0, 1},
	{"shieldChains", "Число переходов щита между целями", "integer", 0, 50},
	{"shieldReturnHit", "Возвращающийся щит задевает ту же цель", "check", 0, 1},
	{"shieldCollisionMiss", "Удар щитом задевает цель только конусом", "check", 0, 1},
	{"guardStunSeconds", "Длительность тяжёлого оглушения при блоке, с", "float", 0, 30},
	{"guardReadyPct", "Доля входящих ударов с подготовленным блоком, %", "float", 0, 100},
	{"guardProjectile", "Парируется снаряд", "check", 0, 1},
	{"initialIgniteDuration", "Полная длительность исходного поджога, с", "float", 0, 120},
	{"initialForgedInFlame", "Зарядов ковки в огне в начале боя", "integer", 0, 10},
	{"heavyStunDuration", "Длительность тяжёлого оглушения цели, с", "float", 0, 120},
	{"wardOverflowPct", "Переполнение рунической защиты от сгустков, %", "float", 0, 200},
	{"leylineContactSeconds", "Секунд на месте появления силовой линии", "float", 0, 120},
	{"onOakswornRoots", "Персонаж стоит над корнями Старого дуба", "check", 0, 1},
	{"bastionSecondsSinceStopped", "Секунд с остановки для первого Бастиона света", "float", 0, 120},
	{"conductiveRuneContacts", "Число проводящих рун, которых касается цель за применение", "integer", 0, 20},
	{"conductiveRuneContactSeconds", "Задержка контакта с проводящей руной после взведения, с", "float", 0, 120},
	{"expiredDiskRate", "Исчезающих песчаных дисков в области цели за секунду", "float", 0, 20},
	{"burningFieldSeconds", "Время цели в области поджога за бой, с", "float", 0, 120},
	{"chayulaKillingHit", "Вестник Чаюлы — номер смертельного попадания атакой", "integer", 0, 100000},
	{"dreamersWrathAtDecay", "Гнев Спящего — применить при запасе Разложения (0 — отключено)", "float", 0, 1e9},
	{"plaguePoisonedKills", "Вестник чумы — убито отравленных врагов", "integer", 0, 100000},
	{"plaguePoisonDPS", "Вестник чумы — урон переносимого яда в секунду", "float", 0, 1e12},
	{"plaguePoisonRemaining", "Вестник чумы — оставшееся время яда, с", "float", 0, 600},
	{"initialDecay", "Запас распада на цели в начале боя", "float", 0, 1000000000.0},
	{"extractionSeconds", "Отрезок поддержания извлечения душ, с", "float", 0.6, 120},
	{"offeringSpikeLifetime", "Время до гибели шипа подношения, с", "float", 0.1, 120},
	{"offeringSkeletons", "Скелетов для шипов подношений", "integer", 0, 100},
	{"minionFireResist", "Исходное сопротивление приспешника огню, %", "float", -200, 90},
	{"minionLossPerSecond", "Внешний урон по одному приспешнику в секунду после защиты", "float", 0, 1000000000.0},
	{"minionLowLifeAt", "Время до низкого здоровья приспешника, с", "float", 0, 120},
	{"alliedMinionMissingLife", "Недостающее здоровье одного союзника в радиусе марша", "float", 0, 1000000000.0},
	{"alliedMinionLife", "Здоровье союзного приспешника в радиусе марша", "float", 0, 1000000000.0},
	{"alliedMinionsInRange", "Живых союзных приспешников в радиусе марша", "integer", 0, 100},
	{"igniteRemainingSeconds", "Остаток поджога в начале боя, с", "float", 0, 100},
	{"electrocutedForRift", "Других целей с электризацией для разломов", "integer", 0, 100},
	{"shockedForRift", "Соседних целей с шоком для разломов", "integer", 0, 100},
	{"bloomsOnTarget", "Попаданий цветков при разрастании за применение", "integer", 0, 20},
	{"fissuresOnTarget", "Трещин кратера, попавших в цель", "integer", 0, 3},
	{"starbornExplosionHits", "Первые взрывы звездопада, попадающие по цели", "integer", 0, 40},
	{"wetPlants", "Растения намокли", "check", 0, 1},
	{"hazardDelay", "Задержка до контакта с ловушкой, с", "float", 0, 20},
	{"fieldSpearsPlaced", "Всего копий за применение, включая копья вне пути", "integer", 0, 70},
	{"fieldSpearsBeforePath", "Копий, поставленных до пересечения с путём цели", "integer", 0, 70},
	{"hazardsCrossed", "Ловушек на пути цели за применение", "integer", 0, 20},
	{"travelFootsteps", "Шагов с попаданием за перемещение", "integer", 0, 50},
	{"sprintedRecently", "Недавно совершён спринт", "check", 0, 1},
	{"pinEventDuration", "Длительность одного обездвиживания, с", "float", 0, 120},
	{"grantedProjectilesOnTarget", "Попаданий снарядами или волнами одного срабатывания", "integer", 1, 50},
	{"stagHitRate", "Попаданий с духами оленя в секунду", "float", 0, 20},
	{"fragmentLaunchRate", "Запусков осколков льда в секунду", "float", 0, 20},
	{"moltenShowerRate", "Срабатываний магмового ливня от предмета в секунду", "float", 0, 20},
	{"poisonToadRate", "Попыток вызвать ядовитую жабу в секунду", "float", 0, 20},
	{"thunderImpactRate", "Срабатываний громового удара от предмета в секунду", "float", 0, 20},
	{"mountainsWakeRate", "Срабатываний дара горы в секунду", "float", 0, 20},
	{"enduranceSlamRate", "Ударов по земле для разломов с затратой заряда выносливости в секунду", "float", 0, 20},
	{"powerHitRate", "Попаданий для лунных лучей с затратой заряда энергии в секунду", "float", 0, 20},
	{"hitFrozenRate", "Попаданий по замороженной цели в секунду", "float", 0, 20},
	{"fragmentKillRate", "Убийств врагов рядом с целью для взрыва плоти в секунду", "float", 0, 20},
	{"heavyStunEventRate", "Сильных оглушений цели в секунду", "float", 0, 20},
	{"drenchEventRate", "Наложений промокания в секунду", "float", 0, 20},
	{"pinEventRate", "Наложений обездвиживания в секунду", "float", 0, 20},
	{"consumedIgniteRate", "Поглощений поджога в секунду", "float", 0, 20},
	{"keeperSacrificeRate", "Жертв Хранителя пламени в секунду", "float", 0, 20},
	{"enemyOnChilledGround", "Противник на охлаждённой земле умения", "check", 0, 1},
	{"fromReadiedStance", "Применение из стойки готовности", "check", 0, 1},
	{"totemOutsidePresence", "Тотем вне зоны присутствия", "check", 0, 1},
	{"recentAttackCriticals", "Недавних критических попаданий атаками персонажа", "integer", 0, 100},
	{"nearbySacrificialMinions", "Подходящих приспешников в радиусе жертвы", "integer", 0, 100},
	{"differentCooldownSkills", "Разных умений с перезарядкой использовано за 8 с", "integer", 0, 100},
	{"totemIncomingHit", "Входящий урон по тотему перед потерей здоровья или щита", "float", 0, 1000000000.0},
	{"stormDistance", "Расстояние от создателя бури до цели, м", "float", 0, 100},
	{"stormAge", "Возраст бури, с", "float", 0, 120},
	{"initialBloodLoss", "Потеря крови целью до начала боя", "float", 0, 1000000000000.0},
	{"externalBloodLossPhysicalDPS", "Внешний физический периодический урон по цели после защиты в секунду", "float", 0, 1000000000},
	{"missFinalSpike", "Цель вне завершающего шипа Ледяного каскада", "check", 0, 1},
	{"cascadeSpikes", "Обычных всплесков Ледяного каскада по цели", "integer", 0, 8},
	{"windCollapse", "Применений до пересечения границы вихря (0 — без пересечения)", "integer", 0, 100},
	{"twisterContact", "Время контакта цели со смерчем, с", "float", 0, 120},
	{"galeGround", "Поверхность под смерчами Лундары, 0 — нет, 1 — холод, 2 — огонь, 3 — молния", "integer", 0, 3},
	{"targetEngulfed", "На цели в начале боя есть поглощение тьмой", "check", 0, 1},
	{"chargedCurse", "При предварительном сотворении проклятия израсходован заряд энергии", "check", 0, 1},
	{"cursedKillsPerSecond", "Убийств проклятых противников рядом с целью в секунду", "float", 0, 100},
	{"shadesAtDetection", "Доступно теней при обнаружении", "integer", 0, 100},
	{"rareKillsPerSecond", "Убийств редких противников усиленной атакой в секунду", "float", 0, 100},
	{"remainingBleedDamage", "Оставшийся урон внешнего кровотечения", "float", 0, 1e12},
	{"sniperFrenzyCharges", "Зарядов ярости при срабатывании метки снайпера", "integer", 1, 10},
	{"offeringMinionLife", "Максимум здоровья защищаемого приспешника", "integer", 0, 100000000},
	{"offeringHitDamage", "Урон удара по защищаемому приспешнику", "float", 0, 1e9},
	{"offeringHitInterval", "Интервал ударов по приспешнику, с", "float", 0.05, 600},
	{"nearbyDrenchedEnemies", "Промокшие цели рядом с противником", "integer", 0, 100},
	{"rainHitPercent", "Доля стрел дождя, попадающих в цель, %", "float", 0, 100},
	{"initialSalvoSeals", "Печати холодного залпа в начале боя", "integer", 0, 10},
	{"salvoIceFragments", "Фрагменты льда для подрыва за бой", "integer", 0, 1000},
	{"outsideSigil", "Герой вне печатей", "check", 0, 1},
	{"initialAnguish", "Муки в начале боя", "integer", 0, 100},
	{"initialHailBolts", "Болты града в начале боя", "integer", 0, 100},
	{"hailMinBolts", "Минимальный запас града перед залпом", "integer", 1, 100},
	{"boltFragments", "Слившихся фрагментов болта в одну цель", "integer", 1, 100},
	{"iceShardWait", "Время до наступания после взведения осколка, с", "float", 0, 60},
	{"plasmaWall", "Цель задевает взрыв плазмы у стены", "check", 0, 1},
	{"siegeExplosionDelay", "Задержка взрыва осадного болта после падения, с", "float", 0, 60},
	{"oilImpactSeconds", "Контакт масляной гранаты с целью после броска, с", "float", 0, 60},
	{"coatedInBlood", "Оружие покрыто кровью при взрыве клинков", "check", 0, 1},
	{"ignitedGround", "Горящая земля под облаком газа", "check", 0, 1},
	{"oilIgnitedGround", "Горящая земля в области масла", "check", 0, 1},
	{"outsideSulphite", "Персонаж вне взрыва сульфитовой гранаты", "check", 0, 1},
	{"initialHeat", "Жар самострела в начале боя", "integer", 0, 100},
	{"nearbyIgnitedEnemies", "Подожжённых врагов рядом с целью", "integer", 0, 1000},
	{"baseLifeFlaskOnKill", "Базовые заряды флакона здоровья за убийство", "float", 0, 1000},
	{"baseManaFlaskOnKill", "Базовые заряды флакона маны за убийство", "float", 0, 1000},
	{"baseCharmOnKill", "Базовые заряды оберега за убийство", "float", 0, 1000},
	{"minionsRevivedRecently", "Приспешники недавно возродились", "check", 0, 1},
	{"persistentUndeadTypes", "Разных видов возрождающейся нежити", "integer", 0, 100},
	{"incomingEffectAt", "Момент получения проклятий и состояний, с", "float", 0, 120},
	{"jaggedEdges", "Осколков на оружии после извлечения проколов", "integer", 0, 100},
	{"barkskinShieldLoss", "Потеря щита от ударов за время действия Дубовой кожи", "float", 0, 1e9},
	{"playerStunPct", "Накопление тяжёлого оглушения у персонажа, %", "float", 0, 100},
	{"bellFireAilments", "Состояния огня на колоколе", "float", 0, 1},
	{"bellColdAilments", "Состояния холода на колоколе", "float", 0, 2},
	{"bellLightningAilments", "Состояния молнии на колоколе", "float", 0, 2},
	{"perfectTiming", "Применение в идеальный момент", "check", 0, 1},
	{"perfectWindowMS", "Базовое окно идеального момента, мс", "float", 0, 60000},
	{"playerLifePct", "Здоровье персонажа для сравнения с целью, %", "float", 0, 100},
	{"targetPoisonStacks", "Действующих ядов на цели", "integer", 0, 1000},
	{"supportBlocks", "Заблокированных ударов до начала ротации", "integer", 0, 1000},
	{"boltsReloadedFour", "Перезаряжено болтов за 4 с", "integer", 0, 1000},
	{"boltsReloadedEight", "Перезаряжено болтов за 8 с", "integer", 0, 1000},
	{"elementsUsedEight", "Разных стихийных умений применено за 8 с", "integer", 0, 100},
	{"enemyIsolated", "Цель изолирована", "check", 0, 1},
	{"actionTravel", "Путь за время применения, м", "float", 0, 1000},
	{"stoicismSeconds", "Секунд с последнего кувырка или смещения", "float", 0, 1000},
	{"supportChannelSeconds", "Время поддержания усиленного умения, с", "float", 0, 1000},
	{"presenceSeconds", "Время в области действия Истощения, с", "float", 0, 3600},
	{"confluxElement", "Стихийное слияние, 0 — среднее, 1 — огонь, 2 — холод, 3 — молния", "integer", 0, 3},
	{"losingRage", "Ярость убывает", "check", 0, 1},
	{"critWaitSeconds", "Время накопления критического удара, с", "float", 0, 1000},
	{"flukeHighPct", "Доля усиленных применений при случайном исходе, %", "float", 0, 100},
	{"projectileChained", "Снаряд уже отскочил по цепи", "check", 0, 1},
	{"projectileForked", "Попадание после развилки снаряда", "check", 0, 1},
	{"piercedTargets", "Сколько целей снаряд уже пронзил", "integer", 0, 100},
	{"projectileHitRecently", "За последние 4 с нанесён удар снарядом атаки", "check", 0, 1},
	{"enemyFullLife", "У цели полное здоровье", "check", 0, 1},
	{"drillContactSeconds", "Перфорация · время контакта бура с целью, с", "float", 0, 3},
	{"perforateReadied", "Перфорация · начать в готовой стойке", "check", 0, 1},
	{"criticalKillsPerSecond", "Убийств критическим ударом в секунду из общего числа", "float", 0, 100},
	{"incomingMinimumPct", "Минимальный входящий урон в процентах от максимального", "float", 0, 100},
	{"windStages", "Стадии Танцующего с ветром перед ударом", "integer", 0, 3},
	{"initialShades", "Тени в начале боя", "integer", 0, 100},
	{"initialDarkness", "Мрак перед нападением из засады", "integer", 0, 100},
	{"shadeLifetime", "Время жизни тени до гибели от ударов, с", "float", 0.01, 120},
	{"enemyLife", "Здоровье цели до модификаторов карты", "float", 1, 1e12},
	{"enemyFinalLife", "Итоговое здоровье цели со всеми поправками", "float", 1, 1e12},
	{"enemyEnergyShield", "Энергетический щит цели", "float", 0, 1e12},
	{"enemyLifeMore", "Больше здоровья у монстров на карте, %", "float", -99, 10000},
	{"enemyResistanceVariant", "Вариант шаблона сопротивлений GGG (1–4)", "integer", 1, 4},
	{"singleAttacker", "Удары только от выбранной цели с учётом заморозки", "check", 0, 1},
	{"incomingInterval", "Интервал входящих попаданий, с", "float", 0.1, 120},
	{"initialShield", "Энергетический щит в начале боя", "float", 0, 1e9},
	{"pickupDelay", "Время до подбора сгустка, с", "float", 0, 120},

	{"electrocutionThreshold", "Урон молнией до электризации цели", "float", 1, 1e12},
	{"disablePartyAura", "Отключить ауру союзника без удаления её свойств", "check", 0, 1},
	{"singleOrbCast", "Поставить сферы только один раз за бой", "check", 0, 1},
	{"outsideOrbs", "Персонаж вне радиуса сфер", "check", 0, 1},
	{"initialOrdnance", "Боезапас от обломков в начале боя", "integer", 0, 100},
	{"skipRemnants", "Не подбирать сгустки", "check", 0, 1},
	{"rainCoverage", "Вероятность попадания разряда Грозы по цели, %", "float", 0, 100},
	{"lifeLeechPct", "Дополнительное похищение здоровья от урона попаданий, %", "float", 0, 100},
	{"manaLeechPct", "Дополнительное похищение маны от урона попаданий, %", "float", 0, 100},
	{"enemyLeechResistance", "Сопротивление цели похищению, %", "float", 0, 100},
	{"powerCharges", "Заряды энергии в начале боя", "integer", 0, 100},
	{"frenzyCharges", "Заряды ярости в начале боя", "integer", 0, 100},
	{"enduranceCharges", "Заряды выносливости в начале боя", "integer", 0, 100},
	{"powerChargeRate", "Получение зарядов энергии из других источников в секунду", "float", 0, 100},
	{"frenzyChargeRate", "Получение зарядов ярости из других источников в секунду", "float", 0, 100},
	{"enduranceChargeRate", "Получение зарядов выносливости из других источников в секунду", "float", 0, 100},
	{"enduranceSpendRate", "Расход зарядов выносливости на другие умения в секунду", "float", 0, 100},
	{"enemyDazed", "Цель оцепенела перед первым ударом", "check", 0, 1},
	{"enemyLightStunImmune", "Цель невосприимчива к лёгкому оглушению", "check", 0, 1},
	{"enemyHeavyStunned", "Цель сильно оглушена", "check", 0, 1},
	{"frostSpreadDistance", "Расстояние от замороженной цели до соседей, м", "float", 0, 100},
	{"whispersLinkedLife", "Шёпот проклятых — здоровье каждого соседнего врага", "float", 1, 1e12},
	{"nearbyEnemies", "Дополнительные цели рядом с противником", "integer", 0, 100},
	{"gambleshotResult", "Выстрел наудачу, 0 — среднее, 1 — развилка, 2 — цепь, 3 — пронзание", "integer", 0, 3},
	{"bombPulses", "Импульсов Морозной бомбы по цели до взрыва", "integer", 1, 40},
	{"rodChains", "Цепных разрядов на один Громоотвод за время его действия", "integer", 0, 8},
	{"spikeDetonateEvery", "Разломов до внешнего клича для взрыва шипов", "integer", 0, 100},
	{"wallSegments", "Участков стены, задевающих цель", "integer", 1, 100},
	{"iceCrystalDelay", "До разрушения ледяных кристаллов, с", "float", 0, 120},
	{"iceCrystalSelf", "Ледяные кристаллы разрушает герой", "check", 0, 1},
	{"wallBreakDelay", "До разрушения стены противником, с", "float", 0, 120},
	{"wallSlam", "Стена разрушена собственным мощным ударом", "check", 0, 1},
	{"meleeHitsPerSecond", "Входящих попаданий в ближнем бою в секунду", "float", 0, 100},
	{"arcticInitialStages", "Стадий ледяной брони в начале боя", "integer", 0, 100},
	{"contagionSpreads", "Переходов инфекции до текущей цели", "integer", 0, 100},
	{"tornadoFire", "Торнадо над горящей землёй", "check", 0, 1},
	{"tornadoCold", "Торнадо над охлаждённой землёй", "check", 0, 1},
	{"tornadoLightning", "Торнадо над наэлектризованной землёй", "check", 0, 1},
	{"minionTravelSeconds", "Время подхода приспешника после призыва, с", "float", 0, 120},
	{"minionLifetime", "Время до гибели призванного приспешника, с", "float", 0.1, 120},
	{"enemyPrimedForStun", "Цель подготовлена к сильному оглушению", "check", 0, 1},
	{"enemyRare", "Редкая цель", "check", 0, 1},
	{"enemyUnique", "Уникальная цель", "check", 0, 1},
	{"bruteWarcry", "Приказывать скелету-громиле применять клич", "check", 0, 1},
	{"minionHitInterval", "Интервал ударов по защищённому приспешнику, с", "float", 0.05, 600},
	{"minionSpecial", "Особые атаки и команды приспешников", "check", 0, 1},
	{"detonateGas", "Взрывать газовое облако сразу после выстрела", "check", 0, 1},
	{"independentCooldowns", "Применять готовые умения без ожидания остальных групп", "check", 0, 1},
	{"projectileContactSeconds", "Время цели в области разрядов одного снаряда, с", "float", 0, 10},
	{"rotationSeconds", "Длительность боя для расчёта затрат, с", "float", 1, 120},
	{"initialMana", "Мана в начале боя", "float", 0, 1e9},
	{"initialLife", "Здоровье в начале боя", "float", 1, 1e9},
	{"lifeFlaskUsed", "Использован флакон жизни", "check", 0, 1},
	{"valakoLightningHitDamage", "Полученный от попаданий урон молнией для «Натиска Валако»", "float", 0, 1e9},
	{"galvanicFieldAttached", "Сфера «Электризующего поля» прикреплена к цели", "check", 0, 1},
	{"fungalMushroomContact", "Гриб взорвался рядом с целью", "check", 0, 1},
	{"fungalMushroomEarlyOther", "Гриб в первые полсекунды уничтожил другой источник", "check", 0, 1},
	{"fungalSporeContact", "Цель внутри облака спор одного гриба", "check", 0, 1},
	{"onConsecratedGround", "Герой на освящённой земле от «Освящения»", "check", 0, 1},
	{"toxicPustuleTriggered", "Гнойник прикреплён при отравлении", "check", 0, 1},
	{"toxicPustulePoisonDamage", "Полученный целью урон от яда за время действия гнойника", "float", 0, 1e9},
	{"minionCount", "Число приспешников на умение", "integer", 1, 100},
	{"pactMinions", "Доступные приспешники для Тёмного договора", "integer", 0, 100},
	{"minionLevel", "Уровень призванных существ", "integer", 1, 100},
	{"minionBaseHit", "Базовый физический урон одного приспешника", "float", 0, 1e9},
	{"minionCritChance", "Базовый шанс критического удара приспешника, %", "float", 0, 100},
	{"empoweredZombies", "Число усиленных зомби среди призванных", "integer", 0, 10},
	{"enemyPower", "Сила противника для получения энергии", "float", 0, 1000},
	{"meleeKillsPerSecond", "Убийств в ближнем бою в секунду", "float", 0, 1000},
	{"meleeStunsPerSecond", "Обычных оглушений в ближнем бою в секунду", "float", 0, 1000},
	{"meleeHeavyStunsPerSecond", "Сильных оглушений в ближнем бою в секунду", "float", 0, 1000},
	{"reloadRollSeconds", "Длительность кувырка для зарядки болтов, с", "float", 0, 60},
	{"crossbowKills", "Убийств усиленными умениями самострела за бой", "integer", 0, 1000},
	{"preyKillSeconds", "Время до убийства добычи, с", "float", 0, 120},
	{"enemyHeavyStunSeconds", "Время до тяжёлого оглушения отмеченной цели, с", "float", 0, 120},
	{"ancestralFireSpell", "Чары огня усилены предками", "check", 0, 1},
	{"bannerCrossed", "Вход в вихрь знамени", "check", 0, 1},
	{"runeContact", "Противник наступает на руны знамени", "check", 0, 1},
	{"stepsPerSecond", "Расстояние за секунду в единицах игры", "float", 0, 100},
	{"nightmareShades", "Существующие тени при превращении", "integer", 0, 20},
	{"flockRavens", "Вороны в стае в начале боя", "integer", 0, 100},
	{"corpseBeetles", "Жуки в начале боя", "integer", 0, 6},
	{"deadSkeletons", "Погибшие скелеты для грозы", "integer", 0, 100},
	{"arsonistSearchDistance", "Расстояние от точки команды до союзника, м", "float", 0, 1000},
	{"arsonistExplosionDistance", "Расстояние от взрываемого союзника до противника, м", "float", 0, 1000},
	{"allyLifePercent", "Оставшееся здоровье союзника для подрыва, %", "float", 0, 100},
	{"minionCommandCooldown", "Перерыв между командами приспешнику, с", "float", 0, 120},
	{"remnantPickupSeconds", "Задержка подбора сгустка, с", "float", 0, 120},
	{"deadMinionLife", "Максимум здоровья погибшего приспешника", "float", 1, 1000000000},
	{"grimRemnants", "Сгустков жизни под обряд воскрешения", "integer", 0, 1000},
	{"preventedPhysicalDamage", "Предотвращённый физический урон до боя", "float", 0, 1000000000},
	{"initialStakes", "Колья в магазине в начале боя", "integer", 0, 100},
	{"initialGlory", "Слава в начале боя", "float", 0, 1000},
	{"sandStages", "Стадии песчаного рывка", "integer", 0, 30},
	{"superchargedSlamStages", "Стадии Сверхмощного удара при отпускании", "integer", 0, 30},
	{"worldcutterStages", "Стадии Разрубателя миров при отпускании", "integer", 1, 30},
	{"timeInfusedSand", "Песок времени в начале боя", "integer", 0, 1000},
	{"chainProjectiles", "Снаряды одной волны, задевающие цель", "integer", 1, 100},
	{"skipLeapDetonation", "Без детонации Грозового скачка", "check", 0, 1},
	{"throughVoltaicBarrier", "Снаряды атаки проходят через стену", "check", 0, 1},
	{"onJaggedGround", "Под целью есть участок неровной земли", "check", 0, 1},
	{"dodgeRollsPerSecond", "Кувырки в секунду", "float", 0, 10},
	{"dodgeRollSeconds", "Длительность кувырка, с", "float", 0.01, 5},
	{"caltropContactSeconds", "До контакта с шипами, с", "float", 0, 120},
	{"chainImpactOffset", "Смещение цели от центра связанного удара, м", "float", 0, 120},
	{"ballistaExplosionSeconds", "От падения болта баллисты до взрыва, с", "float", 0, 120},
	{"dodgeMetresPerSecond", "Путь кувырков за секунду, м", "float", 0, 1000},
	{"playerStunsPerSecond", "Оглушений героя в секунду", "float", 0, 1000},
	{"minionDefenceLostPerSecond", "Относительная защита погибших постоянных приспешников за секунду, %", "float", 0, 100000},
	{"charmChargesPerSecond", "Расход зарядов оберегов в секунду", "float", 0, 10000},
	{"invocationInterval", "Интервал применения вызова, с (0 — при готовности)", "float", 0, 120},
	{"weaknessTopPct", "Пронзание · верхняя граница зоны уязвимости, % здоровья", "float", 0, 100},
	{"breachReturnMiss", "Слияние Повелителя Разлома · цель вне обратного пути", "check", 0, 1},
	{"breachReturnSeconds", "Слияние Повелителя Разлома · время до обратного попадания, с", "float", 0, 120},
	{"sandScourDisks", "Песчаное очищение · дисков на одной цели", "integer", 0, 3},
	{"holdSandScour", "Песчаное очищение · удерживать для перехода в стойку", "check", 0, 1},
	{"sandDiskContactSeconds", "Время контакта с песчаным диском меча, с", "float", 0, 120},
	{"nearbyAlliedTotems", "Других союзных тотемов в радиусе поддержки", "integer", 0, 100},
	{"fireInfusions", "Огненных насыщений в начале боя", "integer", 0, 100},
	{"fireboltHits", "Попаданий малыми огненными снарядами за взрыв", "integer", 0, 12},
	{"killsIgnitedBySkill", "Убитые враги подожжены основной атакой", "check", 0, 1},
	{"dismemberKills", "Расчленений основной атакой за бой", "integer", 0, 1000},
	{"lifeBeforeShatter", "Здоровье замороженного врага перед последним ударом", "float", 0, 1000000000},
	{"supportKillDistance", "Расстояние от погибшего врага до цели, м", "float", 0, 100},
	{"minionRevivals", "Возрождений приспешников за бой", "integer", 0, 1200},
	{"injuredAllies", "Раненых союзников рядом с героем", "integer", 0, 100},
	{"totemDistance", "Расстояние от героя до тотема, м", "float", 0, 100},
	{"totemDeathAfter", "Гибель тотема после установки, с (0 — выживает)", "float", 0, 120},
	{"totemTargetDistance", "Расстояние от тотема до цели, м", "float", 0, 100},
	{"effigyChaosDebuffs", "Эффектов постепенного урона хаосом на цели тотема", "integer", 0, 30},
	{"triggerEnergyRate", "Базовая энергия в секунду вместо расчёта по событиям", "float", 0, 1e6},
	{"enemyIgniteDPS", "Урон активного поджога в секунду до сопротивления цели", "float", 0, 1e12},
	{"presenceDistance", "Расстояние от героя до противника, м", "float", 0, 1000},
	{"presenceExposureBase", "Базовая восприимчивость в присутствии, % (по умолчанию 30)", "float", 0, 100},
	{"enemyBaseCrit", "Базовый шанс критического удара врага, %", "float", 0, 100},
	{"selfWitheredStacks", "Заряды Истощения на герое", "integer", 0, 10},
	{"incomingDot", "Входящий периодический урон в секунду до Истощения", "float", 0, 1e12},
	{"trapKillsPerSecond", "Убийств других врагов в секунду", "float", 0, 100},
	{"trapAilmentsPerKill", "Состояний на каждом убитом враге", "integer", 0, 10},
	{"electrocuteConsumeRate", "Попыток поглотить электризацию в секунду", "float", 0, 100},
	{"visageDamage", "Урон по облику за время обездвиживания", "float", 0, 1e12},
	{"hexElapsedPct", "Доля прошедшего времени проклятия перед взрывом, %", "float", 0, 100},
	{"earthStages", "Стадии Сокрушающей земли при отпускании", "integer", 0, 100},
	{"embersFired", "Сгустков запущено до текущего в одном залпе", "integer", 0, 100},
	{"enemyLifePct", "Здоровье противника перед ударом для добивания, %", "float", 0, 100},
	{"enemyChilled", "Цель охлаждена и уже получила первый удар", "check", 0, 1},
	{"enemyFrozen", "Цель постоянно заморожена внешним источником", "check", 0, 1},
	{"enemyIgnited", "Цель подожжена внешним источником", "check", 0, 1},
	{"trapDetonate", "Ловушки активируются детонатором", "check", 0, 1},
	{"trapStealth", "Первые три ловушки срабатывают при выходе из скрытности", "check", 0, 1},
	{"clusterGrenadeHits", "Попаданий малых гранат по цели за взрыв", "integer", 0, 18},
	{"trapSecondaryHits", "Малых взрывов по одной цели за срабатывание", "integer", 0, 100},
	{"detonateDistance", "Расстояние от центра детонации до ловушек, м", "float", 0, 120},
	{"trapsOnTarget", "Ловушек одного броска, попадающих по цели", "integer", 1, 100},
	{"trapDelay", "Задержка взведения ловушки после броска, с", "float", 0, 120},
	{"trapLifetime", "Срок жизни ловушки после броска, с", "float", 0.01, 120},
	{"trapRearms", "Возможностей повторной активации (Изаро и поля)", "float", 0, 10},
	{"trapChilled", "Недавно охладили противника", "check", 0, 1},
	{"freezeThreshold", "Урон холодом до заморозки цели", "float", 1, 1e12},
	{"freezeRate", "Заморозок в секунду вместо расчёта по порогу", "float", 0, 100},
	{"blockRate", "Блокирований в секунду", "float", 0, 100},
	{"channelUptime", "Доля времени поддержания умения, %", "float", 0, 100},
	{"enemyFireResist", "Сопротивление цели огню, %", "float", -100, 100},
	{"enemyColdResist", "Сопротивление цели холоду, %", "float", -100, 100},
	{"enemyLightningResist", "Сопротивление цели молнии, %", "float", -100, 100},
	{"enemyChaosResist", "Сопротивление цели хаосу, %", "float", -100, 100},
	{"useEnemyArmour", "Учитывать базовую броню по уровню противника", "check", 0, 1},
	{"enemyArmour", "Броня противника до разрушения", "float", 0, 1e9},
	{"enemyArmourBreakRemaining", "Остаток времени разрушения брони в начале боя, с", "float", 0.01, 120},
	{"enemyArmourBreak", "Уже разрушено брони противника, ед.", "float", 0, 1e9},
	{"enemySunderedArmour", "На цель наложена расколотая броня", "check", 0, 1},
	{"enemyPhysicalReduction", "Снижение физического урона от попаданий по цели, %", "float", 0, 100},
	{"enemyAilmentThreshold", "Порог состояний цели", "float", 1, 1e12},
	{"hitsPerUse", "Среднее число попыток попадания за применение", "float", 1, 100},
	{"witheredStacks", "Число эффектов истощения на цели", "integer", 0, clientmeta.Ailments().WitherLimit},
	{"igniteChance", "Итоговый шанс поджога при попадании, %", "float", 0, 100},
	{"shockChance", "Итоговый шанс шока при попадании, %", "float", 0, 100},
	{"poisonChance", "Итоговый шанс отравления при попадании, %", "float", 0, 100},
	{"bleedChance", "Итоговый шанс кровотечения при попадании, %", "float", 0, 100},
	{"enemyMoving", "Цель движется", "check", 0, 1},
	{"aggravatedBleeding", "Кровотечение усугублено", "check", 0, 1},
	{"enemyShocked", "На цель уже действует базовый шок", "check", 0, 1},
	{"piercedEnemy", "Снаряд уже пронзил противника", "check", 0, 1},
}

func isOffenceField(key string) bool {
	return slices.ContainsFunc(offenceFields, func(f offenceField) bool { return f.key == key })
}

func (f offenceField) parse(text string) (float64, bool) {
	if f.kind == "check" {
		if text == "true" {
			return 1, true
		}
		return 0, text == "false"
	}
	v, ok := parseNumber(text)
	return v, ok && v >= f.low && v <= f.high && (f.kind != "integer" || math.Trunc(v) == v)
}

func damageTarget(m build.Model, r *calculation.Result) (native.Target, bool) {
	v := map[string]float64{}
	valid := true
	for _, f := range offenceFields {
		text := m.Config[f.key].Value
		if text == "" {
			continue
		}
		n, ok := f.parse(text)
		if !ok {
			warn(r, "config."+f.key, "Некорректное условие «"+f.name+"». Итоговый DPS недоступен.")
			valid = false
		}
		v[f.key] = n
	}
	t := native.Target{
		Resist: map[string]float64{"Fire": v["enemyFireResist"], "Cold": v["enemyColdResist"], "Lightning": v["enemyLightningResist"], "Chaos": v["enemyChaosResist"]},
		Chance: map[string]float64{}, Threshold: v["enemyAilmentThreshold"], Withered: v["witheredStacks"], HitsPerUse: max(1, v["hitsPerUse"]),
		Moving: v["enemyMoving"] == 1, Aggravated: v["aggravatedBleeding"] == 1, Shocked: v["enemyShocked"] == 1,
	}
	if m.Config["witheredStacks"].Value == "" {
		t.Withered = r.Stats["WitheringPresenceStacks"]
	}
	if p := r.Stats["EnemyAilmentThresholdMultiplier"]; p > 0 && t.Threshold > 0 {
		t.Threshold = max(1, t.Threshold*p)
		v["enemyAilmentThreshold"] = t.Threshold
	}
	presenceExposure(m, r, &t)
	if !targetArmour(m, r, &t) {
		valid = false
	}
	for _, element := range []string{"Fire", "Cold", "Lightning", "Chaos"} {
		t.Resist[element] += r.Modifiers.Resolve("Enemy"+element+"Resist", nil).Base
		r.Stats["Enemy"+element+"Resist"] = t.Resist[element]
	}
	for _, key := range []string{"enemyAilmentThreshold", "electrocutionThreshold", "shockChance"} {
		if x, ok := v[key]; ok {
			r.Stats["Target"+strings.ToUpper(key[:1])+key[1:]] = x
		}
	}
	for _, name := range []string{"Bleed", "Poison", "Ignite", "Shock"} {
		if n, ok := v[strings.ToLower(name)+"Chance"]; ok {
			t.Chance[name] = n
		}
	}
	return t, valid
}

var qualityEffects = map[string]struct{ stat, kind string }{
	"extraPairChance": {"SpellProjectilePairChance", modifier.Base},
	"armourBreak":     {"ArmourBreak", modifier.More},
	"rangePenalty":    {"RangePenalty", modifier.Increase},
	"projectileSpeed": {"ProjectileSpeed", modifier.Increase},
	"attackSpeed":     {"Speed.attack", modifier.Increase},
	"critMore":        {"CritChance", modifier.More},
	"shockChance":     {"ShockChance", modifier.More},
	"coldPenetration": {"Penetration.cold", modifier.Base},
	"durationMs":      {"DurationMs", modifier.Base},
	"durationPct":     {"SkillDuration", modifier.Increase},
	"pierced":         {"Damage.hit", modifier.More},
}

func applySkillStats(r *calculation.Result, g build.Gem, source string, pierced bool) {
	if _, ok := clientmeta.Grenade(g.ID); ok {
		if g.Quality > 0 && !qualityFromAction(r, g, source) {
			warnQuality(r, g, source)
		}
		return
	}
	if _, ok := clientmeta.Ammo(g.ID); ok {
		return
	}
	if g.StatSet > 1 {
		if g.Quality > 0 && !qualityFromAction(r, g, source) {
			warnQuality(r, g, source)
		}
		return
	}
	switch g.ID {
	case rainID:
		r.Stats["DrenchedShockMore"] = 50 * (1 + float64(g.Quality)/100)
		r.Stats["BaseDuration"] = 12
		return
	case remnantsID:
		return
	case orbID:
		r.Stats["BaseDuration"] = 12
	}
	v := clientmeta.Offence(g.ID)
	if v.ShockMagnitude != 0 {
		r.Modifiers.Add("ShockMagnitude", modifier.Increase, v.ShockMagnitude, source)
	}
	if v.ShockChance != 0 {
		r.Modifiers.Add("ShockChance", modifier.More, v.ShockChance, source)
	}
	if v.IgniteMagnitude != 0 {
		r.Modifiers.Add("IgniteMagnitude", modifier.More, v.IgniteMagnitude, source)
	}
	if g.Quality == 0 {
		return
	}
	if len(v.Quality) == 0 {
		if !qualityFromAction(r, g, source) {
			warnQuality(r, g, source)
		}
		return
	}
	for _, key := range slices.Sorted(maps.Keys(v.Quality)) {
		amount := float64(g.Quality) * v.Quality[key] / 1000
		r.Stats["Quality"+strings.ToUpper(key[:1])+key[1:]] = amount
		effect, ok := qualityEffects[key]
		if ok && (key != "pierced" || pierced) {
			r.Modifiers.Add(effect.stat, effect.kind, amount, source+".quality")
		}
	}
}

func warnThreshold(r *calculation.Result, s map[string]float64, t native.Target) {
	if t.Threshold > 0 || s["ElementalFocus"] > 0 {
		return
	}
	_, ignite := t.Chance["Ignite"]
	_, shock := t.Chance["Shock"]
	d := native.SkillDamage{Stats: s, Mods: r.Modifiers}
	if d.IgniteBase() > 0 && !ignite || d.ShockBase() > 0 && !shock && !t.Shocked {
		missing(r, "enemyAilmentThreshold", "Для оценки поджога или шока укажите порог состояний цели либо итоговый шанс. Без этих данных вклад состояния от величины попадания не учтён.")
	}
}
