package engine

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	tradeNumber = regexp.MustCompile(`[+\-]?\d+(?:[.,]\d+)?`)
	tradeMarker = regexp.MustCompile(`\{([^{}]*)\}`)
	tradeWords  = strings.NewReplacer(
		"evasion rating and energy shield", "evasion and energy shield",
		"armour and evasion rating", "armour and evasion",
		"armour, evasion rating and energy shield", "armour, evasion and energy shield",
		"повышение ", "увеличение ", "ё", "е", "+#", "#", "−", "-",
	)
)

func tradePattern(text string) string {
	text = tradeWords.Replace(strings.ToLower(text))
	return strings.Join(strings.Fields(text), " ")
}

func (index *tradeIndex) addPattern(id, label string) {
	if label == "" {
		return
	}
	kind, _, _ := strings.Cut(id, ".")
	key := kind + "." + tradePattern(label)
	// Одно и то же описание у разных свойств не даёт однозначного ID.
	if prev, ok := index.patterns[key]; ok && prev != id {
		index.patterns[key] = ""
		return
	}
	index.patterns[key] = id
}

type itemSearch struct {
	index     *tradeIndex
	implicit  int
	filters   []row
	unmatched []string
	seen      map[string]bool
}

func (index *tradeIndex) suggest(raw string) *itemSearch {
	search := &itemSearch{index: index, seen: map[string]bool{}, filters: []row{}, unmatched: []string{}}
	for _, line := range strings.Split(raw, "\n") {
		search.line(strings.TrimSpace(line))
	}
	return search
}

func (q *itemSearch) line(line string) {
	if line == "" || strings.Trim(line, "-") == "" {
		return
	}
	text := strings.ToLower(line)
	if strings.HasPrefix(text, "implicits:") {
		q.implicit = requiredAmount(strings.TrimPrefix(text, "implicits:"))
		return
	}
	if strings.Contains(tradeMarker.ReplaceAllString(text, ""), ":") {
		return
	}
	kind, plain := q.category(text)
	normalized := strings.ReplaceAll(plain, "−", "-")
	pattern := tradePattern(tradeNumber.ReplaceAllString(normalized, "#"))
	id := q.index.patterns[kind+"."+pattern]
	// Число в названии может быть постоянным, например «за 10 силы».
	if id == "" {
		id = q.index.patterns[kind+"."+tradePattern(normalized)]
	}
	if id == "" || q.seen[id] || len(q.filters) >= 12 {
		if tradeNumber.MatchString(normalized) || kind != "explicit" {
			q.unmatched = append(q.unmatched, line)
		}
		return
	}
	q.seen[id] = true
	filter := row{"id": id, "text": line}
	numbers := tradeNumber.FindAllString(normalized, -1)
	if q.index.numeric[id] && len(numbers) == 1 {
		value, err := strconv.ParseFloat(strings.ReplaceAll(numbers[0], ",", "."), 64)
		if err != nil {
			q.unmatched = append(q.unmatched, line)
			return
		}
		filter["min"] = value
	}
	q.filters = append(q.filters, filter)
}

func (q *itemSearch) category(text string) (string, string) {
	kind := "explicit"
	if q.implicit > 0 {
		q.implicit--
		kind = "implicit"
	}
	for _, name := range []string{"rune", "implicit", "crafted", "fractured", "desecrated", "enchant", "explicit"} {
		suffix := " (" + name + ")"
		if strings.Contains(text, "{"+name+"}") || strings.HasSuffix(text, suffix) {
			kind = name
			text = strings.TrimSuffix(text, suffix)
			break
		}
	}
	return kind, strings.TrimSpace(tradeMarker.ReplaceAllString(text, ""))
}
