// Package local runs file-based resources that need no server.
package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/tarcisiomiranda/devrig/internal/engine"
	"github.com/tarcisiomiranda/devrig/internal/instance"
	"github.com/tarcisiomiranda/devrig/internal/rig"
)

const (
	metadataFile = "devrig.json"
	stateReady   = "ready"
	stateMissing = "missing"
)

var databaseRe = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,62}$`)

var sidecars = []string{"", "-journal", "-wal", "-shm"}

type metadata struct {
	Managed  bool   `json:"devrig.managed"`
	Name     string `json:"name"`
	Engine   string `json:"engine"`
	Database string `json:"database"`
}

type Client struct {
	root string
}

func New(root string) (*Client, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve state directory: %w", err)
	}
	return &Client{root: abs}, nil
}

func (c *Client) Kind() rig.Kind { return rig.KindLocal }

func (c *Client) Close() error { return nil }

func (c *Client) dir(name string) string { return filepath.Join(c.root, name) }

func (c *Client) path(meta *metadata) string {
	return filepath.Join(c.dir(meta.Name), meta.Database+".db")
}

func (c *Client) load(name string) (*metadata, error) {
	if err := instance.ValidateName(name); err != nil {
		return nil, err
	}
	file := filepath.Join(c.dir(name), metadataFile)
	body, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, &rig.NotFoundError{Name: name, Where: "local"}
	}
	if err != nil {
		return nil, fmt.Errorf("read instance metadata: %w", err)
	}
	var meta metadata
	if err := json.Unmarshal(body, &meta); err != nil {
		return nil, fmt.Errorf("parse %s: %w", file, err)
	}
	if !meta.Managed || meta.Name != name || !databaseRe.MatchString(meta.Database) {
		return nil, fmt.Errorf("%s does not describe a devrig instance named %q; leaving it untouched", file, name)
	}
	return &meta, nil
}

func (c *Client) status(meta *metadata) (*rig.Status, error) {
	spec, err := engine.Lookup(meta.Engine)
	if err != nil {
		return nil, err
	}
	path := c.path(meta)
	st := &rig.Status{
		Name:     meta.Name,
		Backend:  rig.KindLocal.String(),
		Engine:   spec.Name.String(),
		State:    stateMissing,
		Database: meta.Database,
		Path:     path,
		URL:      spec.URL("", "", "", 0, path),
	}
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		st.State, st.Ready = stateReady, true
	}
	return st, nil
}

func (c *Client) Up(_ context.Context, opt rig.UpOptions) (*rig.Status, error) {
	if err := instance.ValidateName(opt.Name); err != nil {
		return nil, err
	}
	if opt.Engine == nil || !opt.Engine.File {
		return nil, fmt.Errorf("the local backend only runs file resources such as sqlite; use --backend docker or kube")
	}
	if opt.User != "" || opt.Password != "" || opt.Image != "" || opt.Port != 0 || opt.ContainerPort != 0 {
		return nil, fmt.Errorf("%s is a local file: --user, --password, --image, --port and --container-port do not apply", opt.Engine.Name)
	}
	if opt.Database == "" {
		opt.Database = instance.DefaultDatabase(opt.Name)
	}
	if !databaseRe.MatchString(opt.Database) {
		return nil, fmt.Errorf("invalid database %q: use letters, digits, _, . or - (max 63 chars, no path)", opt.Database)
	}

	existing, err := c.load(opt.Name)
	switch {
	case rig.IsNotFound(err):
	case err != nil:
		return nil, err
	case existing.Engine != opt.Engine.Name.String() || existing.Database != opt.Database:
		if err := c.remove(existing); err != nil {
			return nil, err
		}
	}

	if err := os.MkdirAll(c.dir(opt.Name), 0o700); err != nil {
		return nil, fmt.Errorf("create instance directory: %w", err)
	}
	meta := &metadata{Managed: true, Name: opt.Name, Engine: opt.Engine.Name.String(), Database: opt.Database}
	body, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(c.dir(opt.Name), metadataFile), body, 0o600); err != nil {
		return nil, fmt.Errorf("write instance metadata: %w", err)
	}
	file, err := os.OpenFile(c.path(meta), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create database file: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("create database file: %w", err)
	}
	return c.status(meta)
}

func (c *Client) remove(meta *metadata) error {
	files := make([]string, 0, len(sidecars)+1)
	for _, suffix := range sidecars {
		files = append(files, c.path(meta)+suffix)
	}
	files = append(files, filepath.Join(c.dir(meta.Name), metadataFile))
	for _, file := range files {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove: %w", err)
		}
	}
	entries, err := os.ReadDir(c.dir(meta.Name))
	if err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	if len(entries) == 0 {
		if err := os.Remove(c.dir(meta.Name)); err != nil {
			return fmt.Errorf("remove: %w", err)
		}
	}
	return nil
}

func (c *Client) Down(_ context.Context, name string) (*rig.DownResult, error) {
	res := &rig.DownResult{Name: name, Backend: rig.KindLocal.String(), State: "absent"}
	meta, err := c.load(name)
	if rig.IsNotFound(err) {
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	if err := c.remove(meta); err != nil {
		return nil, err
	}
	res.Removed = true
	return res, nil
}

func (c *Client) Status(_ context.Context, name string) (*rig.Status, error) {
	meta, err := c.load(name)
	if err != nil {
		return nil, err
	}
	return c.status(meta)
}

func (c *Client) List(context.Context) ([]rig.Status, error) {
	entries, err := os.ReadDir(c.root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list local instances: %w", err)
	}
	var out []rig.Status
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		meta, err := c.load(entry.Name())
		if err != nil {
			continue
		}
		st, err := c.status(meta)
		if err != nil {
			continue
		}
		out = append(out, *st)
	}
	return out, nil
}

func (c *Client) URL(ctx context.Context, name string) (string, error) {
	st, err := c.Status(ctx, name)
	if err != nil {
		return "", err
	}
	if !st.Ready {
		return "", fmt.Errorf("instance %q is not ready (state=%s)", name, st.State)
	}
	return st.URL, nil
}

func (c *Client) Logs(_ context.Context, name string, _ int) (*rig.LogsResult, error) {
	if _, err := c.load(name); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("instance %q is a local file and has no logs", name)
}

func (c *Client) Exec(_ context.Context, name string, _ rig.CommandOptions) (*rig.CommandResult, error) {
	if _, err := c.load(name); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("instance %q is a local file: exec needs a container; run your client on `devrig url %s --format go-dsn`", name, name)
}

func (c *Client) Run(_ context.Context, opt rig.RunOptions) (*rig.CommandResult, error) {
	return nil, fmt.Errorf("run needs Docker and cannot --connect to a local file instance such as %q", opt.Connect)
}
