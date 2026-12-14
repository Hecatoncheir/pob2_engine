package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/rules"
)

const rulesHelp = `rules status | rollback | reset
rules install --file ПАКЕТ.yaml --sha256 ОЖИДАЕМЫЙ_SHA256
rules list | export | validate | test | coverage | missing [--file ПАКЕТ.yaml]
rules get ID [--file ПАКЕТ.yaml]
rules explain ID --values '{"value":1600}' [--file ПАКЕТ.yaml]
rules compare [ИСТОЧНИК.yaml] ЦЕЛЬ.yaml
Вместо файла можно указать - для чтения из stdin. По умолчанию выбран активный пакет.
`

func (r runner) ruleText(name string) (string, error) {
	var reader io.Reader = r.in
	if name != "-" {
		f, err := os.Open(name)
		if err != nil {
			return "", err
		}
		defer f.Close()
		reader = f
	}
	raw, err := io.ReadAll(io.LimitReader(reader, rules.MaxBytes+1))
	if err != nil {
		return "", err
	}
	if len(raw) == 0 || len(raw) > rules.MaxBytes {
		return "", fmt.Errorf("неверный размер пакета")
	}
	return string(raw), nil
}
func (r runner) rules(args []string) error {
	if len(args) == 0 || args[0] == "--help" {
		_, err := fmt.Fprint(r.out, rulesHelp)
		return err
	}
	op, rest := args[0], args[1:]
	var in rules.Request
	if (op == "get" || op == "explain") && len(rest) > 0 {
		in.ID, rest = rest[0], rest[1:]
	}
	if op == "compare" && len(rest) == 2 {
		rest = []string{"--file", rest[0], rest[1]}
	}
	fs := flag.NewFlagSet("rules", flag.ContinueOnError)
	fs.SetOutput(r.err)
	file := fs.String("file", "", "пакет YAML")
	sum := fs.String("sha256", "", "ожидаемая контрольная сумма")
	values := fs.String("values", "{}", "числовые параметры JSON")
	if err := fs.Parse(rest); err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(*values), &in.Values); err != nil {
		return err
	}
	if err := r.ruleFiles(op, fs.Args(), *file, &in); err != nil {
		return err
	}
	if op == "install" || op == "rollback" || op == "reset" {
		if op != "install" && (*file != "" || *sum != "") {
			return fmt.Errorf("лишние параметры")
		}
		status, err := rules.Switch(op, []byte(in.YAML), *sum)
		if err != nil {
			return err
		}
		return r.write(status)
	}
	result, err := rules.Query(op, in)
	if err != nil {
		return err
	}
	if op == "export" {
		_, err = io.WriteString(r.out, result.YAML)
		return err
	}
	return r.write(result)
}
func (r runner) ruleFiles(op string, args []string, file string, in *rules.Request) error {
	if op == "compare" && len(args) == 1 {
		text, err := r.ruleText(args[0])
		if err != nil {
			return err
		}
		in.Other = text
	} else if len(args) != 0 || op == "compare" {
		return fmt.Errorf("см. rules --help")
	}
	if file != "" {
		text, err := r.ruleText(file)
		if err != nil {
			return err
		}
		in.YAML = text
	}
	return nil
}
