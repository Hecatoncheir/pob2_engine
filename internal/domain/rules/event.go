package rules

import (
	"fmt"
	"github.com/Hecatoncheir/pob2_engine/internal/domain/clientmeta"
)

// Event хранит имена полей GGG. Время определяется по данным текущего клиента.
type Event struct {
	Skill    string `yaml:"skill"`
	Action   string `yaml:"action"`
	Period   string `yaml:"period"`
	Minimum  string `yaml:"minimum,omitempty"`
	Delay    string `yaml:"delay,omitempty"`
	Duration string `yaml:"duration,omitempty"`
	Limit    string `yaml:"limit,omitempty"`
	Contact  bool   `yaml:"contact,omitempty"`
}

func (e Event) Parameters() (Values, error) {
	parts := clientmeta.Actions(e.Skill)
	if len(parts) != 1 || len(parts[0].Root.Parts) == 0 {
		return nil, fmt.Errorf("неизвестное действие %s", e.Skill)
	}
	part := parts[0].Root.Parts[0]
	if part.ID != e.Action || e.Action == "" || e.Period == "" || e.Contact == (e.Duration != "") {
		return nil, fmt.Errorf("неверное описание события %s", e.Action)
	}
	for _, key := range []string{e.Period, e.Minimum, e.Duration, e.Delay, e.Limit} {
		if key != "" && part.Stats[key] <= 0 {
			return nil, fmt.Errorf("нет положительного значения %s у %s", key, e.Action)
		}
	}
	return part.Stats, nil
}
func (p *Package) validateEvents() error {
	seen := map[string]bool{}
	for _, event := range p.doc.Events {
		if seen[event.Skill] {
			return fmt.Errorf("повторное событие %s", event.Skill)
		}
		seen[event.Skill] = true
		if _, err := event.Parameters(); err != nil {
			return err
		}
	}
	return nil
}
func Periodic(skill string) (Event, bool) {
	for _, e := range Active().doc.Events {
		if e.Skill == skill {
			return e, true
		}
	}
	return Event{}, false
}
