package engine

import (
	"errors"
	"strings"
	"testing"
)

func TestLookupDefaultsToPostgres(t *testing.T) {
	spec, err := Lookup("")
	if err != nil {
		t.Fatalf("Lookup(\"\"): %v", err)
	}
	if spec.Name != Postgres {
		t.Fatalf("default engine = %q, want postgres", spec.Name)
	}
}

func TestLookupPostgresIsImplemented(t *testing.T) {
	for _, in := range []string{"postgres", "POSTGRES", " Postgres "} {
		spec, err := Lookup(in)
		if err != nil {
			t.Fatalf("Lookup(%q): %v", in, err)
		}
		if spec.ContainerPort != 5432 {
			t.Fatalf("port = %d, want 5432", spec.ContainerPort)
		}
	}
}

func TestContainerEnginesHaveFullSpecs(t *testing.T) {
	for name, port := range map[string]int{"mysql": 3306, "mariadb": 3306, "postgres": 5432} {
		spec, err := Lookup(name)
		if err != nil {
			t.Fatalf("Lookup(%q): %v", name, err)
		}
		if spec.File || spec.ContainerPort != port || spec.DefaultImage == "" || spec.StartTimeout <= 0 ||
			spec.Env == nil || spec.ClientEnv == nil || spec.URL == nil || spec.GoDSN == nil {
			t.Fatalf("incomplete spec for %s: %+v", name, spec)
		}
	}
}

func TestMySQLFamilyEnv(t *testing.T) {
	for name, prefix := range map[Name]string{MySQL: "MYSQL", MariaDB: "MARIADB"} {
		got := strings.Join(specs[name].Env("u", "p", "d"), " ")
		want := prefix + "_ROOT_PASSWORD=p " + prefix + "_DATABASE=d " + prefix + "_USER=u " + prefix + "_PASSWORD=p"
		if got != want {
			t.Fatalf("%s env = %q, want %q", name, got, want)
		}
		root := strings.Join(specs[name].Env("root", "p", "d"), " ")
		if strings.Contains(root, "_USER=") {
			t.Fatalf("%s must not create a second root: %q", name, root)
		}
	}
}

func TestMySQLURLAndDSN(t *testing.T) {
	for _, name := range []Name{MySQL, MariaDB} {
		spec := specs[name]
		if got := spec.URL("u", "p@:/", "127.0.0.1", 3307, "d"); got != "mysql://u:p%40%3A%2F@127.0.0.1:3307/d" {
			t.Fatalf("%s URL = %q", name, got)
		}
		if got := spec.GoDSN("u", "p", "127.0.0.1", 3307, "d"); got != "u:p@tcp(127.0.0.1:3307)/d" {
			t.Fatalf("%s DSN = %q", name, got)
		}
	}
}

func TestSQLiteURLAndDSN(t *testing.T) {
	spec := specs[SQLite]
	if !spec.File {
		t.Fatal("sqlite must be a file engine")
	}
	if got := spec.URL("", "", "", 0, "/tmp/a/x.db"); got != "sqlite:////tmp/a/x.db" {
		t.Fatalf("URL = %q", got)
	}
	if got := spec.GoDSN("", "", "", 0, "/tmp/a/x.db"); got != "/tmp/a/x.db" {
		t.Fatalf("DSN = %q", got)
	}
}

func TestUnknownEngine(t *testing.T) {
	_, err := Lookup("oracle")
	if err == nil {
		t.Fatal("expected an error for an unknown engine")
	}
	var unknown *ErrUnknown
	if !errors.As(err, &unknown) {
		t.Fatalf("Lookup(\"oracle\") error = %T, want *ErrUnknown", err)
	}
	if unknown.Name != "oracle" {
		t.Fatalf("ErrUnknown.Name = %q, want oracle", unknown.Name)
	}
}

func TestKnownEngines(t *testing.T) {
	if got := strings.Join(Known(), ","); got != "mariadb,mysql,postgres,sqlite" {
		t.Fatalf("Known() = %s", got)
	}
}

func TestPostgresEnvAndURL(t *testing.T) {
	spec := Default()
	env := strings.Join(spec.Env("u", "p", "d"), " ")
	for _, want := range []string{"POSTGRES_USER=u", "POSTGRES_PASSWORD=p", "POSTGRES_DB=d"} {
		if !strings.Contains(env, want) {
			t.Fatalf("env = %q, missing %q", env, want)
		}
	}
	if got := spec.URL("u", "p", "127.0.0.1", 5555, "d"); !strings.HasSuffix(got, "?sslmode=disable") {
		t.Fatalf("URL = %q, must end with ?sslmode=disable", got)
	}
}
