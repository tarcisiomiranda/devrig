package local

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tarcisiomiranda/devrig/internal/engine"
	"github.com/tarcisiomiranda/devrig/internal/rig"
)

func sqliteSpec(t *testing.T) *engine.Spec {
	t.Helper()
	spec, err := engine.Lookup("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func newClient(t *testing.T) *Client {
	t.Helper()
	c, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLifecycle(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	opt := rig.UpOptions{Name: "my-app", Engine: sqliteSpec(t)}
	st, err := c.Up(ctx, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Ready || st.Backend != "local" || st.Database != "my_app_test" || !filepath.IsAbs(st.Path) {
		t.Fatalf("status = %+v", st)
	}
	if err := os.WriteFile(st.Path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Up(ctx, opt); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(st.Path); string(body) != "data" {
		t.Fatalf("matching up must reuse the file, got %q", body)
	}
	url, err := c.URL(ctx, "my-app")
	if err != nil || !strings.HasPrefix(url, "sqlite:///") {
		t.Fatalf("URL = %q, %v", url, err)
	}
	items, err := c.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("List = %+v, %v", items, err)
	}
	if err := os.WriteFile(st.Path+"-wal", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := c.Down(ctx, "my-app")
	if err != nil || !res.Removed {
		t.Fatalf("Down = %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Dir(st.Path)); !os.IsNotExist(err) {
		t.Fatalf("instance directory survived: %v", err)
	}
	res, err = c.Down(ctx, "my-app")
	if err != nil || res.Removed || res.State != "absent" {
		t.Fatalf("second Down = %+v, %v", res, err)
	}
	if _, err := c.Status(ctx, "my-app"); !rig.IsNotFound(err) {
		t.Fatalf("Status = %v, want not found", err)
	}
}

func TestDownKeepsFilesItDidNotCreate(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	st, err := c.Up(ctx, rig.UpOptions{Name: "app", Engine: sqliteSpec(t)})
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(filepath.Dir(st.Path), "keep.txt")
	if err := os.WriteFile(foreign, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Down(ctx, "app"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatalf("foreign file removed: %v", err)
	}
}

func TestDownRefusesUnmanagedDirectory(t *testing.T) {
	c := newClient(t)
	dir := c.dir("app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, metadataFile)
	if err := os.WriteFile(file, []byte(`{"name":"app","database":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Down(context.Background(), "app"); err == nil {
		t.Fatal("expected a refusal")
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("unmanaged file removed: %v", err)
	}
}

func TestUpReplacesOnDifferentDatabase(t *testing.T) {
	ctx := context.Background()
	c := newClient(t)
	first, err := c.Up(ctx, rig.UpOptions{Name: "app", Engine: sqliteSpec(t), Database: "one"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Up(ctx, rig.UpOptions{Name: "app", Engine: sqliteSpec(t), Database: "two"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first.Path); !os.IsNotExist(err) {
		t.Fatalf("old database survived: %v", err)
	}
}

func TestUpRejectsWhatCannotApply(t *testing.T) {
	spec := sqliteSpec(t)
	for name, opt := range map[string]rig.UpOptions{
		"postgres":  {Name: "app", Engine: engine.Default()},
		"port":      {Name: "app", Engine: spec, Port: 1},
		"user":      {Name: "app", Engine: spec, User: "u"},
		"image":     {Name: "app", Engine: spec, Image: "x"},
		"traversal": {Name: "app", Engine: spec, Database: "../escape"},
		"name":      {Name: "../app", Engine: spec},
	} {
		if _, err := newClient(t).Up(context.Background(), opt); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestSQLiteClientAcceptsTheFile(t *testing.T) {
	bin, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Skip("sqlite3 not installed")
	}
	st, err := newClient(t).Up(context.Background(), rig.UpOptions{Name: "app", Engine: sqliteSpec(t)})
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bin, st.Path, "create table t(v); insert into t values (7); select v from t;").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "7" {
		t.Fatalf("sqlite3: %q, %v", out, err)
	}
}
