package engine

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

const artHash = "5aa079de5dd96f3e8f43b4051b5aa10863fc8acd181214b087fc0b9777c6b6b1"

type artIndex map[string]*zip.File

var clientArt = sync.OnceValues(loadArt)

func loadArt() (artIndex, error) {
	path := os.Getenv("POB2_GAME_ART")
	if path == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(filepath.Dir(exe), "client-art.zip")
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// Индекс и его дескриптор остаются общими до завершения процесса.
	index, err := readArt(file)
	if err != nil {
		file.Close()
	}
	return index, err
}

func readArt(file *os.File) (artIndex, error) {
	h := sha256.New()
	size, err := io.Copy(h, io.LimitReader(file, (128<<20)+1))
	if err != nil {
		return nil, err
	}
	if size > 128<<20 || fmt.Sprintf("%x", h.Sum(nil)) != artHash {
		return nil, fmt.Errorf("неверная контрольная сумма client-art.zip")
	}
	z, err := zip.NewReader(file, size)
	if err != nil {
		return nil, err
	}
	return indexArt(z)
}

func indexArt(z *zip.Reader) (artIndex, error) {
	file, err := z.Open("index.json")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var refs map[string]string
	if err = json.NewDecoder(file).Decode(&refs); err != nil {
		return nil, err
	}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[f.Name] = f
	}
	index := artIndex{}
	for k, name := range refs {
		index[k] = files[name]
	}
	return index, nil
}

func gemImages(ctx context.Context, a row) (row, error) {
	index, err := clientArt()
	if err != nil {
		return nil, err
	}
	ids, _ := a["ids"].([]any)
	icons := []row{}
	for _, value := range ids {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		id, _ := value.(string)
		file := index["gem/"+id]
		if file == nil {
			continue
		}
		data, err := readIcon(file)
		if err != nil {
			return nil, err
		}
		icons = append(icons, row{"id": id, "data": data, "source": "ggg-client", "mimeType": "image/png"})
	}
	return row{"source": source, "icons": icons}, nil
}

func readIcon(file *zip.File) ([]byte, error) {
	f, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
