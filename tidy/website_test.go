package tidy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebsiteDemoIsTheRealApp(t *testing.T) {
	read := func(parts ...string) string {
		data, err := os.ReadFile(filepath.Join(append([]string{".."}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	for _, name := range []string{"app.js", "style.css"} {
		if read("frontend", name) != read("docs", "demo", name) {
			t.Errorf("docs/demo/%s is out of date, run: cp frontend/%s docs/demo/", name, name)
		}
	}
	page := strings.Replace(read("docs", "demo", "index.html"), "<script src=\"demo.js\"></script>\n", "", 1)
	if page != read("frontend", "index.html") {
		t.Error("docs/demo/index.html must be frontend/index.html plus the demo.js line")
	}
}
