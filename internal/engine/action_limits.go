package engine

import "github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"

// Пояснение сохраняет код unsupported. Наличие таблицы или признака урона
// само по себе не подтверждает, что умеем исполнять действие.
func actionLimit(id string) string {
	chains := clientmeta.Actions(id)
	if len(chains) == 0 {
		return "В снимке клиента нет действия этого камня."
	}
	if len(chains) > 1 {
		return "Для камня с несколькими действиями не определён порядок их выполнения."
	}
	c := chains[0]
	if c.Unused {
		return "В снимке клиента действие отмечено как неиспользуемое."
	}
	if len(c.Linked) > 0 {
		return "Не рассчитана последовательность связанных действий этого камня."
	}

	switch c.Root.Kind {
	case "attack":
		return "Для этой атаки не реализованы требования к оружию или порядок попаданий."
	case "buff", "reservation":
		return "Не рассчитано усиление от этого умения."
	case "trigger":
		return "Не рассчитаны условия или частота срабатывания этого умения."
	case "summon":
		return "Не рассчитаны действия призванного существа."
	case "dot":
		return "Не рассчитаны величина или длительность периодического урона."
	case "curse":
		return "Не рассчитано действие проклятия на цель."
	case "warcry":
		return "Не рассчитано действие боевого клича."
	}
	return "Для основного камня нет поддерживаемого диапазона базового урона."
}
