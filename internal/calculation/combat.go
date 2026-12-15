package calculation

// CombatEvent хранит состояние в момент действия, включая фактический расход ресурсов.
type CombatEvent struct {
	At       float64    `json:"at"`
	Group    int        `json:"group"`
	Kind     string     `json:"kind"`
	Skill    string     `json:"skill,omitempty"`
	Mana     float64    `json:"mana"`
	Life     float64    `json:"life"`
	Charges  [3]float64 `json:"charges"`
	Damage   float64    `json:"damage,omitempty"`
	Duration float64    `json:"duration,omitempty"`
	Weight   float64    `json:"-"`
}

type CombatLog struct {
	Events  []CombatEvent `json:"events"`
	Omitted int           `json:"omitted"`
	Trial   bool          `json:"trial"`
	Bins    []float64     `json:"damage"`
	Seconds float64       `json:"seconds"`
}
