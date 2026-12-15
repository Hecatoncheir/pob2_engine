package build

import (
	"strings"
	"testing"
)

func TestExternalTreeAndRotation(t *testing.T) {
	const input = `<PathOfBuilding2><Build className="Shadow" level="43" mainSocketGroup="2"/><Tree><Spec classId="4" treeVersion="1_0" nodes="722"/></Tree>
 <Skills><SkillSet id="1"><Skill includeInFullDPS="nil"/><Skill includeInFullDPS="nil"/></SkillSet></Skills>
 <Config><ConfigSet id="1"><Input name="conditionEnemyChilled" boolean="true"/></ConfigSet></Config></PathOfBuilding2>`
	for _, tc := range []struct {
		version, expected, include string
		excluded                   bool
	}{
		{"1_0", "1.0.0", "nil", false}, {"1_0", "1.0.0", "false", true}, {"1_1", "1_1", "true", false}, {"0_5", "0_5", "false", true},
	} {
		xml := strings.Replace(input, "1_0", tc.version, 1)
		xml = strings.ReplaceAll(xml, `"nil"`, `"`+tc.include+`"`)
		d, err := Parse([]byte(xml))
		if err != nil {
			t.Fatal(err)
		}
		m, err := d.Model()
		if err != nil || m.TreeVersion != tc.expected || m.Config["enemyChilled"].Value != "true" || m.Groups[1].ExcludeFromDPS != tc.excluded || m.Groups[0].ExcludeFromDPS != (tc.include != "true") {
			t.Fatalf("%+v %v", m, err)
		}
		raw, err := d.Export()
		if err != nil || !strings.Contains(string(raw), `treeVersion="`+tc.version+`"`) {
			t.Fatal("Изменилась версия в исходном документе")
		}
	}
}
