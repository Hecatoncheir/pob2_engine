package build

import (
	"regexp"
	"strconv"
)

var passiveChoicePattern = regexp.MustCompile(`\{([0-9]+),([0-9]+)\}`)

func readPassiveChoices(raw string) map[string]int {
	var choices map[string]int
	for _, selection := range passiveChoicePattern.FindAllStringSubmatch(raw, -1) {
		node, nodeErr := strconv.Atoi(selection[1])
		effect, effectErr := strconv.Atoi(selection[2])
		if nodeErr != nil || effectErr != nil || node == 0 || effect == 0 {
			continue
		}
		if choices == nil {
			choices = make(map[string]int)
		}
		choices[strconv.Itoa(node)] = effect
	}
	return choices
}
