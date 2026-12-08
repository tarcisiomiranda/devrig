// Package engine holds every database-specific detail devrig needs.
package engine

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Name identifies a supported database engine.
type Name string

func (n Name) String() string { return string(n) }

const (
	Postgres Name = "postgres"
	MySQL    Name = "mysql"
	MariaDB  Name = "mariadb"
	SQLite   Name = "sqlite"
)

// Spec is everything devrig needs to run one database engine.
type Spec struct {
	Name Name

	File bool

	DefaultImage  string
	ContainerPort int
	StartTimeout  time.Duration

	DefaultUser     string
	DefaultPassword string

	Env       func(user, password, database string) []string
	URL       func(user, password, host string, port int, database string) string
	GoDSN     func(user, password, host string, port int, database string) string
	ClientEnv func(user, password, host string, port int, database string) map[string]string
}

var specs = map[Name]*Spec{
	Postgres: {
		Name:            Postgres,
		DefaultImage:    "postgres:16-alpine",
		ContainerPort:   5432,
		StartTimeout:    30 * time.Second,
		DefaultUser:     "test",
		DefaultPassword: "test",
		Env: func(user, password, database string) []string {
			return []string{
				"POSTGRES_USER=" + user,
				"POSTGRES_PASSWORD=" + password,
				"POSTGRES_DB=" + database,
			}
		},
		ClientEnv: func(user, password, host string, port int, database string) map[string]string {
			return map[string]string{
				"PGHOST":     host,
				"PGPORT":     fmt.Sprint(port),
				"PGUSER":     user,
				"PGPASSWORD": password,
				"PGDATABASE": database,
				"PGSSLMODE":  "disable",
			}
		},
		// sslmode=disable: local throwaway Postgres has no TLS.
		URL:   postgresURL,
		GoDSN: postgresURL,
	},

	MySQL: {
		Name:            MySQL,
		DefaultImage:    "mysql:8",
		ContainerPort:   3306,
		StartTimeout:    2 * time.Minute,
		DefaultUser:     "test",
		DefaultPassword: "test",
		Env:             mysqlEnv("MYSQL"),
		ClientEnv:       mysqlClientEnv,
		URL:             mysqlURL,
		GoDSN:           mysqlDSN,
	},

	MariaDB: {
		Name:            MariaDB,
		DefaultImage:    "mariadb:11",
		ContainerPort:   3306,
		StartTimeout:    time.Minute,
		DefaultUser:     "test",
		DefaultPassword: "test",
		Env:             mysqlEnv("MARIADB"),
		ClientEnv:       mysqlClientEnv,
		URL:             mysqlURL,
		GoDSN:           mysqlDSN,
	},

	SQLite: {
		Name: SQLite,
		File: true,
		URL: func(_, _, _ string, _ int, path string) string {
			return "sqlite:///" + filepath.ToSlash(path)
		},
		GoDSN: func(_, _, _ string, _ int, path string) string { return path },
	},
}

func postgresURL(user, password, host string, port int, database string) string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		user, password, host, port, database)
}

func mysqlEnv(prefix string) func(user, password, database string) []string {
	return func(user, password, database string) []string {
		env := []string{
			prefix + "_ROOT_PASSWORD=" + password,
			prefix + "_DATABASE=" + database,
		}
		if user != "root" {
			env = append(env, prefix+"_USER="+user, prefix+"_PASSWORD="+password)
		}
		return env
	}
}

func mysqlClientEnv(_, password, host string, port int, _ string) map[string]string {
	return map[string]string{
		"MYSQL_HOST":     host,
		"MYSQL_TCP_PORT": fmt.Sprint(port),
		"MYSQL_PWD":      password,
	}
}

func mysqlURL(user, password, host string, port int, database string) string {
	u := url.URL{
		Scheme: "mysql",
		User:   url.UserPassword(user, password),
		Host:   net.JoinHostPort(host, strconv.Itoa(port)),
		Path:   "/" + database,
	}
	return u.String()
}

func mysqlDSN(user, password, host string, port int, database string) string {
	return fmt.Sprintf("%s:%s@tcp(%s)/%s",
		user, password, net.JoinHostPort(host, strconv.Itoa(port)), url.PathEscape(database))
}

// ErrUnknown is returned for a resource devrig has never heard of.
type ErrUnknown struct{ Name string }

func (e *ErrUnknown) Error() string {
	return fmt.Sprintf("unknown resource %q — known: %s", e.Name, strings.Join(Known(), ", "))
}

// Default is the engine used when the caller does not pick one.
func Default() *Spec { return specs[Postgres] }

// Lookup returns the spec for an engine name.
func Lookup(name string) (*Spec, error) {
	if name == "" {
		return specs[Postgres], nil
	}
	spec, ok := specs[Name(strings.ToLower(strings.TrimSpace(name)))]
	if !ok {
		return nil, &ErrUnknown{Name: name}
	}
	return spec, nil
}

// Known lists every engine name devrig runs.
func Known() []string {
	out := make([]string, 0, len(specs))
	for n := range specs {
		out = append(out, string(n))
	}
	sort.Strings(out)
	return out
}
