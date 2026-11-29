package pobwindow

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
)

type BuildLocations struct {
	Paths   []string `json:"paths"`
	Default string   `json:"default,omitempty"`
}

func DiscoverBuildLocations() BuildLocations {
	result := BuildLocations{Paths: []string{}}
	home, _ := os.UserHomeDir()
	for _, parent := range buildParents(runtime.GOOS, home) {
		path, err := filepath.EvalSymlinks(filepath.Join(parent, "Path of Building (PoE2)", "Builds"))
		if err == nil && directoryExists(path) && !slices.Contains(result.Paths, path) {
			result.Paths = append(result.Paths, path)
		}
	}
	if runtime.GOOS != "windows" && filepath.IsAbs(home) && wineExecutable() == "" {
		result.Default = filepath.Join(home, "Documents", "PoE2")
	}
	return result
}

func buildParents(system, home string) []string {
	if system == "windows" {
		return windowsBuildParents()
	}
	if !filepath.IsAbs(home) {
		return nil
	}
	if system == "darwin" {
		return []string{filepath.Join(home, "Library", "Application Support"), filepath.Join(home, "Documents")}
	}
	if system != "linux" {
		return nil
	}
	data := os.Getenv("XDG_DATA_HOME")
	if !filepath.IsAbs(data) {
		data = filepath.Join(home, ".local", "share")
	}
	flatpak := filepath.Join(home, ".var", "app", "community.pathofbuilding.PathOfBuilding", "data")
	parents := []string{nativeBuildParent(data), nativeBuildParent(flatpak)}
	return append(parents, wineBuildParents(home)...)
}

func nativeBuildParent(root string) string {
	return filepath.Join(root, "RustyPathOfBuilding2", "userdata")
}

func wineBuildParents(home string) []string {
	prefix := os.Getenv("WINEPREFIX")
	if !filepath.IsAbs(prefix) {
		prefix = filepath.Join(home, ".wine")
	}
	root := filepath.Join(prefix, "drive_c", "users")
	users, _ := os.ReadDir(root)
	var result []string
	for _, user := range users {
		if user.IsDir() {
			result = append(result, filepath.Join(root, user.Name(), "Documents"), filepath.Join(root, user.Name(), "My Documents"))
		}
	}
	return result
}

func wineExecutable() string {
	for _, name := range []string{"wine", "wine64"} {
		if executable, err := exec.LookPath(name); err == nil {
			return executable
		}
	}
	return ""
}

func directoryExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
