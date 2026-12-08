package cmd

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"

	"github.com/tarcisiomiranda/devrig/internal/kube"
	"github.com/tarcisiomiranda/devrig/internal/local"
	"github.com/tarcisiomiranda/devrig/internal/rig"
)

func newLocalBackend() (*local.Client, error) {
	return local.New(filepath.Join(kube.StateDir(), "sqlite"))
}

type localFirst struct {
	local rig.Backend
	open  func(ctx context.Context) (rig.Backend, error)

	once      sync.Once
	container rig.Backend
	err       error
}

func (l *localFirst) containers(ctx context.Context) (rig.Backend, error) {
	l.once.Do(func() { l.container, l.err = l.open(ctx) })
	return l.container, l.err
}

func (l *localFirst) owner(ctx context.Context, name string) (rig.Backend, error) {
	_, err := l.local.Status(ctx, name)
	if err == nil {
		return l.local, nil
	}
	if !rig.IsNotFound(err) {
		return nil, err
	}
	return l.containers(ctx)
}

func (l *localFirst) Kind() rig.Kind { return rig.KindAuto }

func (l *localFirst) Close() error {
	if l.container != nil {
		return l.container.Close()
	}
	return nil
}

func (l *localFirst) Up(ctx context.Context, opt rig.UpOptions) (*rig.Status, error) {
	if opt.Engine != nil && opt.Engine.File {
		if other, err := l.containers(ctx); err == nil {
			if _, err := other.Status(ctx, opt.Name); err == nil {
				return nil, fmt.Errorf("name %q already belongs to a container instance; run `devrig down %s` or pick another --name", opt.Name, opt.Name)
			}
		}
		return l.local.Up(ctx, opt)
	}
	if _, err := l.local.Status(ctx, opt.Name); !rig.IsNotFound(err) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("name %q already belongs to a local instance; run `devrig down %s` or pick another --name", opt.Name, opt.Name)
	}
	other, err := l.containers(ctx)
	if err != nil {
		return nil, err
	}
	return other.Up(ctx, opt)
}

func (l *localFirst) Down(ctx context.Context, name string) (*rig.DownResult, error) {
	b, err := l.owner(ctx, name)
	if err != nil {
		return nil, err
	}
	return b.Down(ctx, name)
}

func (l *localFirst) Status(ctx context.Context, name string) (*rig.Status, error) {
	b, err := l.owner(ctx, name)
	if err != nil {
		return nil, err
	}
	return b.Status(ctx, name)
}

func (l *localFirst) URL(ctx context.Context, name string) (string, error) {
	b, err := l.owner(ctx, name)
	if err != nil {
		return "", err
	}
	return b.URL(ctx, name)
}

func (l *localFirst) Logs(ctx context.Context, name string, tail int) (*rig.LogsResult, error) {
	b, err := l.owner(ctx, name)
	if err != nil {
		return nil, err
	}
	return b.Logs(ctx, name, tail)
}

func (l *localFirst) List(ctx context.Context) ([]rig.Status, error) {
	files, err := l.local.List(ctx)
	if err != nil {
		return nil, err
	}
	other, err := l.containers(ctx)
	if err != nil {
		if len(files) > 0 {
			return files, nil
		}
		return nil, err
	}
	items, err := other.List(ctx)
	if err != nil {
		return nil, err
	}
	return append(items, files...), nil
}

func commandBackend(b rig.Backend) (rig.CommandBackend, error) {
	commands, ok := b.(rig.CommandBackend)
	if !ok {
		return nil, fmt.Errorf("backend %s does not support commands", b.Kind())
	}
	return commands, nil
}

func (l *localFirst) Exec(ctx context.Context, name string, opt rig.CommandOptions) (*rig.CommandResult, error) {
	b, err := l.owner(ctx, name)
	if err != nil {
		return nil, err
	}
	commands, err := commandBackend(b)
	if err != nil {
		return nil, err
	}
	return commands.Exec(ctx, name, opt)
}

func (l *localFirst) Run(ctx context.Context, opt rig.RunOptions) (*rig.CommandResult, error) {
	var b rig.Backend
	var err error
	if opt.Connect != "" {
		b, err = l.owner(ctx, opt.Connect)
	} else {
		b, err = l.containers(ctx)
	}
	if err != nil {
		return nil, err
	}
	commands, err := commandBackend(b)
	if err != nil {
		return nil, err
	}
	return commands.Run(ctx, opt)
}
