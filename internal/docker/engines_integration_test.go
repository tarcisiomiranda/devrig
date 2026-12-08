//go:build integration

package docker

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/tarcisiomiranda/devrig/internal/engine"
	"github.com/tarcisiomiranda/devrig/internal/rig"
)

func TestMySQLFamilyLifecycle(t *testing.T) {
	for _, tc := range []struct{ engine, client, user string }{
		{"mysql", "mysql", "test"},
		{"mariadb", "mariadb", "test"},
		{"mariadb", "mariadb", "root"},
	} {
		t.Run(tc.engine+"-"+tc.user, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			c, err := New(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			spec, err := engine.Lookup(tc.engine)
			if err != nil {
				t.Fatal(err)
			}
			name := fmt.Sprintf("%s-it-%d", tc.engine, time.Now().UnixNano())
			t.Cleanup(func() {
				cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if _, err := c.Down(cleanup, name); err != nil {
					t.Errorf("cleanup %s: %v", name, err)
				}
			})
			opt := rig.UpOptions{Name: name, Engine: spec, User: tc.user, Database: "family_test"}
			st, err := c.Up(ctx, opt)
			if err != nil {
				t.Fatal(err)
			}
			if !st.Ready || !strings.HasPrefix(st.URL, "mysql://"+tc.user+":test@127.0.0.1:") {
				t.Fatalf("status = %+v", st)
			}
			again, err := c.Up(ctx, opt)
			if err != nil || again.ContainerID != st.ContainerID {
				t.Fatalf("up must reuse: %+v, %v", again, err)
			}
			var stdout, stderr bytes.Buffer
			res, err := c.Exec(ctx, name, rig.CommandOptions{
				Argv:   []string{tc.client, "-u", tc.user, "-N", "-e", "CREATE TABLE s(v int); INSERT INTO s VALUES (7); SELECT v FROM s", "family_test"},
				Stdout: &stdout, Stderr: &stderr,
			})
			if err != nil || res.ExitCode != 0 || strings.TrimSpace(stdout.String()) != "7" {
				t.Fatalf("exec: %+v, %v, stdout=%q stderr=%q", res, err, stdout.String(), stderr.String())
			}
		})
	}
}
