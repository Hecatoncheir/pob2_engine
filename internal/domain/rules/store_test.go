package rules

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func customTest(t *testing.T, old, replacement string) ([]byte, string) {
	t.Helper()
	raw := []byte(strings.Replace(string(embedded), old, replacement, 1))
	sha := fmt.Sprintf("%x", sha256.Sum256(raw))
	if sha == builtin().sha {
		t.Fatal(old)
	}
	return raw, sha
}
func TestStoreAndRollback(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("POB2_RULES_DIR", dir)
	raw, sha := customTest(t, "value / 100", "value / 100 + 0")
	if _, err := Switch("install", raw, "bad"); err == nil {
		t.Fatal("неверная сумма принята")
	}
	s, err := Switch("install", raw, sha)
	if err != nil || !s.Restart || s.SHA256 != sha {
		t.Fatal(s, err)
	}
	if p, err := restore(); err != nil || p.sha != sha {
		t.Fatal(err)
	}
	if _, err := Switch("install", raw, sha); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, sha+".yaml"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := restore(); err == nil {
		t.Fatal("принят повреждённый файл")
	}
	s, err = Switch("rollback", nil, "")
	if err != nil || !s.Builtin {
		t.Fatal(s, err)
	}
	if _, err := Switch("rollback", nil, ""); err == nil {
		t.Fatal("откат на повреждённый пакет")
	}
	if p, err := restore(); err != nil || p != builtin() {
		t.Fatal(err)
	}
}
func TestContract(t *testing.T) {
	t.Setenv("POB2_RULES_DIR", t.TempDir())
	for _, pair := range [][2]string{{"27353744", "invalid"}, {"key: \"maximum life\"", "key: \"renamed\""}, {"unit: percent", "unit: seconds"}, {"key: \"life\", stat: \"LifeBonus\"", "key: \"life\", stat: \"UnknownStat\""}} {
		raw, sha := customTest(t, pair[0], pair[1])
		if _, err := Switch("install", raw, sha); err == nil {
			t.Error(pair)
		}
	}
}

func TestFirstMissingRuleFollowsDocumentOrder(t *testing.T) {
	base := builtin()
	empty := Package{doc: document{Client: base.doc.Client}}
	want := "нарушен контракт " + base.doc.Rules[0].ID
	for range 20 {
		if err := empty.compatible(base); err == nil || err.Error() != want {
			t.Fatalf("ожидается %q, получено %v", want, err)
		}
	}
}
