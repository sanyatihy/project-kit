package kit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestARefreshMovesOnlyTheKitPin(t *testing.T) {
	root := t.TempDir()
	workflow := filepath.Join(root, ".github/workflows/check.yml")
	if err := os.MkdirAll(filepath.Dir(workflow), 0o755); err != nil {
		t.Fatal(err)
	}
	before := "      - run: go install example.com/other@v1.0.0\n" +
		"      - run: go install github.com/sanyatihy/project-kit/cmd/kit@v0.14.0\n"
	if err := os.WriteFile(workflow, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}

	res := &Result{}
	if err := refreshKitPin(root, "v0.15.0", res); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(workflow)
	want := strings.Replace(before, "kit@v0.14.0", "kit@v0.15.0", 1)
	if string(raw) != want {
		t.Errorf("refresh wrote\n%s\nwant\n%s", raw, want)
	}
	if len(res.Refreshed) != 1 {
		t.Errorf("refreshed = %v, want the workflow named once", res.Refreshed)
	}

	// A development build has no version a proxy resolves, so it moves nothing.
	for _, version := range []string{"dev", "v0.15.1-0.20261201120000-abcdef123456+dirty"} {
		if err := refreshKitPin(root, version, &Result{}); err != nil {
			t.Fatal(err)
		}
	}
	if raw, _ := os.ReadFile(workflow); string(raw) != want {
		t.Errorf("a dev build moved the pin: %s", raw)
	}
}
