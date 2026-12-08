# TODO

## Engines

Shipped: Postgres, MySQL, MariaDB and SQLite. Known gaps:

- **No `exec`/`run` for SQLite.** It is a host file; mounting it into a helper
  image would be a new contract.
- **MySQL and MariaDB on Kubernetes were not exercised against a real cluster.**
  `test:integration:kube` covers Postgres only.

## Kubernetes backend

Shipped: pod + detached `kubectl port-forward`, auto-detection, `--namespace`,
`--context`, `--kubeconfig`, `--cpu`, `--memory`, `list -A`. See
[specs/kube.yaml](specs/kube.yaml). Known gaps:

- **No Service/NodePort option.** Exposure is always a local tunnel, which is
  the only thing that needs no RBAC beyond `pods/portforward`. A cluster where
  a long-lived tunnel is unwanted would want `--expose nodeport`, gated on the
  caller actually being allowed to create Services.
- **No `prune` for orphans.** A pod whose forward is gone (or whose owner walked
  away) keeps running; only `down <name>` removes it. `list` shows it with
  `ready: false` and no port.
- **The forward is per machine.** `~/.local/state/devrig/forwards` is local
  state: two people pointing at the same instance each get their own tunnel and
  their own local port, which is intended but worth stating.
- **No in-cluster mode.** For a test that runs *inside* the cluster, the useful
  output is the pod IP or a Service DNS name, not `127.0.0.1`. That is a
  different contract for `url` and is deliberately not guessed at.
- **Integration test needs a cluster.** `mise run test:integration:kube` skips
  itself when kubectl cannot reach one; set `DEVRIG_TEST_NAMESPACE` to pick the
  namespace it creates the pod in.

## Podman as an instance backend

**Deliberately not done.** Podman speaks the Docker Engine API, so pointing
`internal/docker` at the Podman socket (`CONTAINER_HOST`, `podman machine
inspect`, `podman info --format '{{.Host.RemoteSocket.Path}}'`) would give
`devrig up postgres --backend podman` for little code. It is not built because
on the machines that have Podman the tests run through kubectl: Podman is the
build-and-push tool there, and a laptop has Docker. If a Podman-only box ever
needs `up`, the work is a `Kind` value, socket discovery and a `Backend`
field of `"podman"`; nothing in the lifecycle changes.

## Smaller items

- `up` has no `--reuse=false` flag; today reuse is implicit when the config matches.
- No `prune` command for stopped instances (`list` shows them, `down` takes one name).
- `logs` does not follow; `--tail` only (both backends).
- Consider `--host` for binding beyond loopback (deliberately not exposed yet:
  these containers have throwaway credentials).
- `push` reports the digest best effort: Podman via `--digestfile`, Docker by
  parsing stdout. An empty digest is not an error.
- `build --platform` takes one platform; multi-arch manifest lists are out of
  scope.

## Beyond databases

The name is deliberate: `devrig` is "the rig your dev loop runs on", not "a
Postgres launcher". Caches, brokers and object storage fit the same lifecycle
(`up` → `url` → `down`) and the same Docker layer.

Before adding a non-database resource, settle two things:

1. ~~**`up` argument shape.**~~ **Settled in v0.2.0**: the resource comes first
   (`devrig up postgres --name <instance>`), `--engine` is gone. Old invocations
   fail with the replacement command.
2. **What `url` means for a resource with no DSN.** Redis and Postgres both have
   URLs; MinIO has an endpoint plus credentials; Kafka has a bootstrap server.
   Either `url` stays a single string per resource, or `status` becomes the
   documented interface for anything richer.

Readiness is per resource, exactly like the engine probes: TCP accept is never
enough (Redis answers PING before loading an RDB; Kafka accepts before the
broker registers).
