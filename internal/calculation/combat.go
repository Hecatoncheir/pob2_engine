package calculation

// CombatEvent хранит состояние в момент действия, включая фактический расход ресурсов.
type CombatEvent struct {
	At          float64            `json:"at"`
	Group       int                `json:"group"`
	Kind        string             `json:"kind"`
	Skill       string             `json:"skill,omitempty"`
	Mana        float64            `json:"mana"`
	Life        float64            `json:"life"`
	Shield      *float64           `json:"shield,omitempty"`
	Charges     [3]float64         `json:"charges"`
	Damage      float64            `json:"damage,omitempty"`
	Duration    float64            `json:"duration,omitempty"`
	Weight      float64            `json:"-"`
	TrialDamage map[string]float64 `json:"-"`
}

// CombatEffect описывает один интервал [Start, End). Chance меньше единицы
// означает вероятность наложения за одно действие, а не наблюдавшийся эффект.
type CombatEffect struct {
	Kind   string  `json:"kind"`
	Start  float64 `json:"start"`
	End    float64 `json:"end"`
	Chance float64 `json:"chance"`
}

type CombatLog struct {
	Effects        []CombatEffect       `json:"effects,omitempty"`
	EffectsOmitted int                  `json:"effectsOmitted,omitempty"`
	Events         []CombatEvent        `json:"events"`
	Omitted        int                  `json:"omitted"`
	Trial          bool                 `json:"trial"`
	DamageByType   []map[string]float64 `json:"damageByType,omitempty"`
	Bins           []float64            `json:"damage"`
	Seconds        float64              `json:"seconds"`
}
