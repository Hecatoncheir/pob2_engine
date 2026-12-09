package pob

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Hecatoncheir/pob2_engine/internal/build"
)

func TestLuaCharacterDownloadPreservesNulls(t *testing.T) {
	engine := localCalculator(t)
	library, _ := luaLibrary(engine.layout.Runtime, engine.layout.Native)
	program := fmt.Sprintf(`package.path = %q .. "/lua/?.lua;" .. package.path
		local json = require("dkjson")
		local bridge = dofile("../poblegacy/assets/lua/bridge_characters.lua")()
		local body = [[{"character":{"name":"Witch","class":"Witch","level":42,
			"passives":{"hashes":[1],"quest_stats":null},
			"skills":[{"gemSockets":["W",null],"corrupted":null}]}}]]
		main = { lastToken = "test", lastRefreshToken = "refresh", api = {
			authToken = "test", refreshToken = "refresh",
			DownloadCharacter = function(_, _, _, done) done(body) end
		} }
		urlEncode = function(name) return name end
		local request = { protocol = 1, method = "getCharacter", id = "1", params = {name = "Witch"} }
		local result
		assert(bridge.handle(request, function(value) result = value end))
		local character = json.decode(json.encode(assert(result)), 1, json.null).character
		assert(character.skills[1].gemSockets[2] == json.null)
		assert(character.skills[1].corrupted == json.null)
		assert(character.passives.quest_stats == json.null)
	`, filepath.ToSlash(engine.layout.Runtime))
	if err := runLua(library, program); err != nil {
		t.Fatal(err)
	}
}

func TestLuaCharacterSupportSocketsSurviveSkillGroupEdit(t *testing.T) {
	engine := localCalculator(t)
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	const character = `{
		"name":"Witch","class":"Witch","level":42,"league":null,
		"equipment":null,"jewels":null,"passives":{"hashes":[54447],"quest_stats":null},
		"skills":[
			{"typeLine":"Fireball","properties":[],"gemSockets":["W","W","W","W"],
			 "socketedItems":[{"typeLine":"Pierce I","support":true,"properties":[]}]},
			{"typeLine":"Unknown","properties":[],"gemSockets":["W"]},
			{"typeLine":"Fireball","properties":[],"gemSockets":["W","W"]},
			{"typeLine":"Flame Wall","properties":[]},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":{"count":5}},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":["W",null]},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":["W",null,"W"]},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":[null,"W"]},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":[null]},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":null},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":["R"]},
			{"typeLine":"Ice Nova","properties":[],"gemSockets":["W","W","W","W","W","W"]},
			{"typeLine":"Spark","properties":[],"gemSockets":[]}
		]
	}`
	xml, err := engine.GenerateCharacter(ctx, json.RawMessage(character))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(xml, "pob2SupportSocketCount=") != 3 {
		t.Fatal("ожидались три записи о ячейках в XML")
	}
	doc, err := build.Parse([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}
	checkImportedSocketReport(t, ctx, engine, doc)
	checkImportedCompatibleSockets(t, ctx, engine, doc)
	const fireball = "Metadata/Items/Gems/SkillGemFireball"
	edited, err := engine.ResolveSkillGroup(ctx, doc, build.SkillGroupEdit{
		GroupID: 1,
		Gems: []build.SkillGroupGem{
			{ID: fireball, SourceIndex: 1, Level: 14},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	checkImportedSocketReport(t, ctx, engine, edited)
}

func checkImportedCompatibleSockets(t *testing.T, ctx context.Context, engine *Calculator, doc *build.Document) {
	t.Helper()
	model, err := doc.Model()
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, group := range model.Groups {
		if group.Gems[0].Name != "Spark" {
			continue
		}
		result, err := engine.CompatibleSupports(ctx, doc, build.SkillSupportTarget{GroupID: uint32(group.ID), TargetIndex: 1})
		if err != nil {
			t.Fatal(err)
		}
		if sockets := result.Sockets; sockets == nil || sockets.Capacity == nil || *sockets.Capacity != 0 {
			t.Fatalf("неверная вместимость %s: %+v", result.EffectID, sockets)
		}
		checked++
	}
	if checked != 1 {
		t.Fatalf("ожидалась одна группа с Искрой, проверено: %d", checked)
	}
}

func checkImportedSocketReport(t *testing.T, ctx context.Context, engine *Calculator, doc *build.Document) {
	t.Helper()
	raw, err := engine.ReadBuildReport(ctx, doc, "Witch")
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		MaxSupportGems int
		Groups         []struct {
			Gems []struct {
				Name               string
				SupportSocketCount *int
			}
		}
	}
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	type socketCount struct {
		gem   string
		count int
	}
	var counts []socketCount
	for _, group := range report.Groups {
		for _, gem := range group.Gems {
			if gem.SupportSocketCount != nil {
				counts = append(counts, socketCount{gem.Name, *gem.SupportSocketCount})
			}
		}
	}
	want := []socketCount{{"Fireball", 4}, {"Fireball", 2}, {"Spark", 0}}
	if report.MaxSupportGems != 5 || !slices.Equal(counts, want) {
		t.Fatalf("максимум %d, вместимость импортированных камней %v", report.MaxSupportGems, counts)
	}
}
