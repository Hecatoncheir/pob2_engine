package application

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/calculation"
)

type factoryCalculator struct {
	calculation.Calculator
	calls int
}

const newBuildXML = `<PathOfBuilding2><Build level="42" className="Witch"/></PathOfBuilding2>`

func (c *factoryCalculator) GenerateBuild(context.Context, *uint32, uint32) (string, error) {
	c.calls++
	return newBuildXML, nil
}

func (c *factoryCalculator) GenerateCharacter(context.Context, json.RawMessage) (string, error) {
	c.calls++
	return newBuildXML, nil
}

func TestGeneratedCreationSurvivesRecoveryAndDoesNotPersistCharacterJSON(t *testing.T) {
	ctx := t.Context()
	journal := &testJournal{}
	engine := &factoryCalculator{}
	service, err := OpenServiceWithCalculator(ctx, journal, engine)
	if err != nil {
		t.Fatal(err)
	}
	cmd := CreateSession{SessionID: "witch", BuildName: "Ведьма", RequestID: "character"}
	character := []byte(`{"name":"Тестовые исходные данные"}`)
	first, err := service.ImportCharacter(ctx, cmd, character)
	if err != nil || first.Revision != 1 || first.BuildRevision != 1 {
		t.Fatalf("первая ревизия: %+v, %v", first, err)
	}
	recovered, err := OpenServiceWithCalculator(ctx, journal, engine)
	if err != nil {
		t.Fatal(err)
	}
	again, err := recovered.ImportCharacter(ctx, cmd, character)
	if err != nil || again != first || engine.calls != 1 || len(journal.changes) != 1 {
		t.Fatalf("повтор заново подготовил XML или изменил ревизию: %+v, %v", again, err)
	}
	if strings.Contains(journal.changes[0].Create.XML, "Тестовые исходные данные") || strings.Contains(first.BuildXML, createSourcePrefix) {
		t.Fatal("сырой вход попал в журнал или служебный комментарий попал в снимок")
	}
	_, err = recovered.ImportCharacter(ctx, cmd, []byte(`{"name":"Другой персонаж"}`))
	expectCode(t, err, RequestConflict)
	_, err = recovered.CreateBuild(ctx, cmd, BuildSeed{Level: 42})
	expectCode(t, err, RequestConflict)
}

func TestGeneratedCreationDoesNotReuseAnEmptySessionRequest(t *testing.T) {
	ctx := t.Context()
	engine := &factoryCalculator{}
	service := NewServiceWithCalculator(engine)
	cmd := CreateSession{SessionID: "witch", BuildName: "Ведьма", RequestID: "create"}
	if _, err := service.Create(ctx, cmd); err != nil {
		t.Fatal(err)
	}
	_, err := service.CreateBuild(ctx, cmd, BuildSeed{Level: 42})
	expectCode(t, err, RequestConflict)
	if engine.calls != 0 {
		t.Fatal("движок начал подготовку заведомо конфликтующей сессии")
	}
}
