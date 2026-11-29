package pobwindow

import "golang.org/x/sys/windows"

func windowsBuildParents() []string {
	documents, err := windows.KnownFolderPath(windows.FOLDERID_Documents, 0)
	if err != nil || documents == "" {
		return nil
	}
	return []string{documents}
}
