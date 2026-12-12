package engine

import (
	"archive/zip"
	"bytes"
	"os"
	"testing"

	"github.com/Hecatoncheir/pob2_engine/internal/domain/native"
)

func sampleArchive(t *testing.T) *zip.Reader {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	for path, content := range map[string]string{"index.json": `{"gem/A":"one.png","inventory/A":"two.png","gem/B":"one.png"}`, "one.png": "panel", "two.png": "bag"} {
		f, err := writer.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(data.Bytes()), int64(data.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return z
}

func TestIndexArt(t *testing.T) {
	ix, err := indexArt(sampleArchive(t))
	if err != nil {
		t.Fatal(err)
	}
	if ix["gem/A"] != ix["gem/B"] || ix["gem/Unknown"] != nil {
		t.Fatal("неверные ссылки на общую текстуру")
	}
	for key, want := range map[string]string{"gem/B": "panel", "inventory/A": "bag"} {
		have, err := readIcon(ix[key])
		if err != nil || string(have) != want {
			t.Fatalf("%s: %q, %v", key, have, err)
		}
	}
}

func TestInvalidArtPackage(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "art*.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = readArt(f); err == nil {
		t.Fatal("неизвестная версия пакета принята")
	}
}

func TestOfficialNodeArt(t *testing.T) {
	classes, err := native.Classes()
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range classes {
		nodes, err := native.Positions(class.Name, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, node := range nodes {
			if node.Kind != "ClassStart" && node.Kind != "Socket" && node.Icon == "" {
				t.Errorf("%s: отсутствует значок узла %d", class.Name, node.ID)
			}
		}
	}
}
