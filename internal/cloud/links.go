package cloud

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

// The filename is descriptive only: file IDs and share tokens still control access.
func filenameSegment(name string) string {
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || unicode.IsControl(r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		name = "file"
	}
	return url.PathEscape(name)
}

func FilePath(f File) string {
	return fmt.Sprintf("/cloud/file/%d/%s", f.ID, filenameSegment(f.Name))
}

func SharePath(token string, f File) string {
	return "/cloud/share/" + url.PathEscape(token) + "/" + filenameSegment(f.Name)
}

// PublicPath contains an opaque, file-scoped capability, not an enumerable ID.
func PublicPath(token string, f File) string {
	return "/cloud/link/" + url.PathEscape(token) + "/" + filenameSegment(f.Name)
}


// StreamPath opens a watch page; DownloadPath forces an attachment.
func StreamPath(token string, f File) string {
 return "/s/" + url.PathEscape(token) + "/" + filenameSegment(f.Name)
}
func DownloadPath(token string, f File) string {
 return "/d/" + url.PathEscape(token) + "/" + filenameSegment(f.Name)
}
