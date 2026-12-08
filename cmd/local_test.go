package cmd

import (
	"context"
	"errors"
	"testing"

	"github.com/tarcisiomiranda/devrig/internal/engine"
	"github.com/tarcisiomiranda/devrig/internal/local"
	"github.com/tarcisiomiranda/devrig/internal/rig"
)

func localOver(t *testing.T, containers rig.Backend) *localFirst {
	t.Helper()
	files, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &localFirst{local: files, open: func(context.Context) (rig.Backend, error) {
		if containers == nil {
			return nil, errors.New("no backend available")
		}
		return containers, nil
	}}
}

func sqliteUp(t *testing.T, name string) rig.UpOptions {
	t.Helper()
	spec, err := engine.Lookup("sqlite")
	if err != nil {
		t.Fatal(err)
	}
	return rig.UpOptions{Name: name, Engine: spec}
}

func TestSQLiteNeedsNoContainerBackend(t *testing.T) {
	ctx := context.Background()
	l := localOver(t, nil)
	if _, err := l.Up(ctx, sqliteUp(t, "app")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.URL(ctx, "app"); err != nil {
		t.Fatal(err)
	}
	items, err := l.List(ctx)
	if err != nil || len(items) != 1 {
		t.Fatalf("List = %+v, %v", items, err)
	}
	res, err := l.Down(ctx, "app")
	if err != nil || !res.Removed {
		t.Fatalf("Down = %+v, %v", res, err)
	}
	if _, err := l.List(ctx); err == nil {
		t.Fatal("with nothing local, the backend failure must surface")
	}
}

func TestNamesAreNotSharedAcrossLocalAndContainers(t *testing.T) {
	ctx := context.Background()
	taken := &stubBackend{kind: rig.KindDocker, status: &rig.Status{Name: "app"}}
	if _, err := localOver(t, taken).Up(ctx, sqliteUp(t, "app")); err == nil {
		t.Fatal("sqlite must not shadow a container instance")
	}

	free := &stubBackend{kind: rig.KindDocker, err: &rig.NotFoundError{Name: "app"}}
	l := localOver(t, free)
	if _, err := l.Up(ctx, sqliteUp(t, "app")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Up(ctx, rig.UpOptions{Name: "app", Engine: engine.Default()}); err == nil || free.upCalls != 0 {
		t.Fatalf("container up must refuse a local name: calls=%d err=%v", free.upCalls, err)
	}
}

func TestSQLiteDoesNotDependOnClusterPermissions(t *testing.T) {
	forbidden := &stubBackend{kind: rig.KindKube, err: errors.New("pods is forbidden")}
	if _, err := localOver(t, forbidden).Up(context.Background(), sqliteUp(t, "app")); err != nil {
		t.Fatalf("Up: %v", err)
	}
}
