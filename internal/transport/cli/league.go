package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/Hecatoncheir/pob2_engine/internal/engine"
)

type leagueArgs struct{ file, from, out, expect string }

func (r runner) league(ctx context.Context, args []string) error {
	if len(args) == 0 || args[0] == "--help" {
		_, err := fmt.Fprintln(r.out, "league version\nleague snapshot --out СНИМОК.json [--file СБОРКА.xml]\nleague compare --from СНИМОК.json|0.5.5 [--file СБОРКА.xml] [--out КОПИЯ.xml --expect ХЕШ]")
		return err
	}
	var a leagueArgs
	fs := r.flags("league " + args[0])
	fs.StringVar(&a.file, "file", "", "сборка XML")
	fs.StringVar(&a.from, "from", "", "снимок предыдущей лиги или 0.5.5")
	fs.StringVar(&a.out, "out", "", "новый файл без замены существующего")
	fs.StringVar(&a.expect, "expect", "", "хеш предварительного просмотра копии")
	if err := parse(fs, args[1:]); err != nil {
		return err
	}
	if args[0] == "version" {
		return r.write(engine.LeagueVersion())
	}
	c, err := engine.New()
	if err != nil {
		return err
	}
	xml, err := r.leagueXML(ctx, a.file)
	if err != nil {
		return err
	}
	switch args[0] {
	case "snapshot":
		return r.snapshotLeague(ctx, c, a, xml)
	case "compare":
		return r.compareLeague(ctx, c, a, xml)
	default:
		return &UsageError{Err: fmt.Errorf("ожидается league snapshot или league compare")}
	}
}

func (r runner) leagueXML(ctx context.Context, path string) ([]byte, error) {
	if path == "" {
		return nil, nil
	}
	xml, err := r.readInput(ctx, path)
	if err != nil {
		return nil, err
	}
	if len(xml) == 0 {
		return nil, fmt.Errorf("пустая сборка XML")
	}
	return xml, nil
}

func (r runner) snapshotLeague(ctx context.Context, c *engine.Calculator, a leagueArgs, xml []byte) error {
	if a.out == "" || a.from != "" || a.expect != "" {
		return fmt.Errorf("для снимка укажите --out и при необходимости --file")
	}
	snapshot, err := c.LeagueSnapshot(ctx, xml)
	if err != nil {
		return err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	if err = writeNew(a.out, data); err != nil {
		return err
	}
	return r.write(snapshot.Baseline.Catalog.Version)
}

func (r runner) compareLeague(ctx context.Context, c *engine.Calculator, a leagueArgs, xml []byte) error {
	old, err := readBaseline(a.from)
	if err != nil {
		return err
	}
	report, err := c.CompareLeague(ctx, old, xml)
	if err != nil {
		return err
	}
	if a.out != "" {
		if report.Preview == "" || a.expect != report.Preview {
			return fmt.Errorf("копия недоступна или проверка устарела. Повторите сравнение")
		}
		if err = writeNew(a.out, report.Copy); err != nil {
			return err
		}
	}
	return r.write(report)
}

func readBaseline(path string) (engine.Baseline, error) {
	if path == "0.5.5" {
		return engine.PreviousTree()
	}
	if strings.TrimSpace(path) == "" {
		return engine.Baseline{}, fmt.Errorf("укажите исходный снимок через --from")
	}
	const limit = 32 << 20
	info, err := os.Stat(path)
	if err != nil {
		return engine.Baseline{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return engine.Baseline{}, fmt.Errorf("требуется файл снимка до 32 МиБ")
	}
	f, err := os.Open(path)
	if err != nil {
		return engine.Baseline{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return engine.Baseline{}, err
	}
	if len(raw) > limit {
		return engine.Baseline{}, fmt.Errorf("снимок больше 32 МиБ")
	}
	return engine.ReadLeagueSnapshot(raw)
}

func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if os.IsExist(err) {
		return fmt.Errorf("файл уже существует. Выберите новое имя")
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
