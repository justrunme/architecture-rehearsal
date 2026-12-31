# Architecture Rehearsal

Know what breaks before you deploy — and prove whether you were right.

[![CI](https://github.com/justrunme/architecture-rehearsal/actions/workflows/ci.yml/badge.svg)](https://github.com/justrunme/architecture-rehearsal/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/justrunme/architecture-rehearsal)](https://github.com/justrunme/architecture-rehearsal/releases)
[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Case study](https://img.shields.io/badge/case-justrunme.com-111111)](https://justrunme.com/cases/architecture-rehearsal/)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/justrunme/architecture-rehearsal/badge)](https://securityscorecards.dev/viewer/?uri=github.com/justrunme/architecture-rehearsal)

A routine Kubernetes change adds `maxUnavailable: 100%` and `maxSurge: 0`. kubeconform, kube-linter, conftest, kyverno and a server-side dry-run all accept it. Applied for real, it takes the service to 0 ready pods for about 12 seconds. `rehearsal argo-impact` blocks it before the apply.

![Terminal recording: five standard checks pass, rehearsal blocks the change, and applying it anyway leaves 0 of 3 pods ready for 11.9 seconds](docs/assets/rollout-demo.svg)

Drawn from a [recorded run](demo/transcript.txt) on a kind cluster (rehearsal 1.8.2, October 2026). The outage plays at recorded speed. [Run it yourself](demo/README.md) or [change the settings in your browser](https://justrunme.com/cases/architecture-rehearsal/#gate-demo).

Evidence: [docs/EVIDENCE.md](docs/EVIDENCE.md)

Case study: [Architecture Rehearsal](https://justrunme.com/cases/architecture-rehearsal/) · [Andrey Lesnikov](https://justrunme.com/)

## What it does

- Builds a causal architecture graph from a cluster baseline and rehearses a proposed change
- Gates deploy with approve / warn / block / unknown using a deterministic policy engine
- Verifies post-deploy observations against rehearsed scenarios and writes a content-addressed evidence chain
- Explains Argo CD sync impact (`rehearsal argo-impact`) — scheduling, PVC, NetworkPolicy, PDB, blast radius — without re-implementing Argo diff ([docs](docs/argo-impact-gate.md))
- Blocks risky GitOps syncs inside the cluster via an Argo CD **PreSync** hook (`rehearsal argo-presync`) so CI bypass (manual/UI sync) cannot skip the gate ([docs](docs/argo-presync-gate.md))

## Why

- Blast radius should be simulated before apply, not discovered in production
- Missing data must not become a false approve; every gate decision links to evidence

## Quickstart

```bash
make demo && make e2e
make e2e-argo   # Argo CD impact gate fixtures (PASS/BLOCK scenarios)
make build && ./bin/rehearsal version
```

## Argo CD PreSync gate

Platform teams: run the change-impact gate as a PreSync Job on every sync (not only in CI). Fail closed on `BLOCK`/`UNKNOWN`; optional audited break-glass annotations on the Application. Kind e2e: `make e2e-argo-presync` · metrics in [docs/EVIDENCE.md](docs/EVIDENCE.md).

## Architecture

```mermaid
flowchart LR
  CLI[cmd/rehearsal] --> Collect[internal/collect]
  Collect --> Graph[internal/graph]
  Graph --> Analyze[internal/analyze]
  Analyze --> Gate[policy gate]
  Gate --> Evidence[internal/evidence + chain]
  Op[cmd/rehearsal-operator] --> CRD[api/v1beta1]
  Helm[deploy/helm] --> Op
  CI[.github/workflows/ci.yml] --> Rel[release.yml]
```

## How it works

```mermaid
flowchart LR
  subgraph Collect["1 · Collect"]
    K8s[(Cluster dump)]
    Base[baseline.json]
    K8s --> Base
  end

  subgraph Model["2 · Model"]
    Graph[Causal architecture graph]
    Base --> Graph
  end

  subgraph Propose["3 · Propose"]
    Change[change.json]
  end

  subgraph Rehearse["4 · Rehearse"]
    Scenarios[Scenarios + impact]
    Graph --> Scenarios
    Change --> Scenarios
  end

  subgraph Gate["5 · Gate"]
    Policy[Policy engine]
    Dec{approve / warn / block / unknown}
    Scenarios --> Policy --> Dec
  end

  subgraph Observe["6 · Observe"]
    Obs[observed.json]
  end

  subgraph Verify["7 · Verify"]
    V[Causal verify]
    Obs --> V
    Scenarios --> V
  end

  subgraph Calibrate["8 · Calibrate"]
    C[Scenario accuracy]
    V --> C
  end

  Dec -->|deploy allowed| Observe
  V --> Evidence[(Evidence chain + digests)]
```

**Pipeline (short form):**

```text
Collect → Model → Propose → Rehearse → Gate → Observe → Verify → Calibrate
```

---

## Architecture details

```mermaid
flowchart TB
  subgraph Clients
    CLI[rehearsal CLI]
    CI[CI / GitOps]
    CR[RehearsalRun CR]
  end

  subgraph Cluster
    OP[rehearsal-operator<br/>controller-runtime]
    CP[control plane serve<br/>HTTP API + workers]
    SQL[(SQLite / Postgres)]
    Blob[(Content-addressed blobs)]
    CR --> OP
    OP -->|"REHEARSAL_API_URL + token<br/>(Deployment only)"| CP
    CLI --> CP
    CI --> CP
    CP --> SQL
    CP --> Blob
  end

  subgraph Outputs
    Report[Impact report]
    Chain[Evidence chain / DSSE]
    Status[CR status · jobId · evidenceDigest]
    OP --> Status
    CP --> Report
    CP --> Chain
  end
```

### Operator trust boundary

```mermaid
flowchart LR
  User[User with create CR] -->|spec: baseline / change only| CR[RehearsalRun]
  CR --> OP[Operator]
  Deploy[Operator Deployment] -->|REHEARSAL_API_URL| OP
  Secret[Secret] -->|REHEARSAL_API_TOKEN| OP
  OP -->|Bearer token| API[Control plane]

  style User fill:#fee,stroke:#c33
  style Deploy fill:#efe,stroke:#3a3
  style Secret fill:#efe,stroke:#3a3
```

| Source | API URL | Token |
| ------ | ------- | ----- |
| Operator Deployment / Secret | **Yes** | **Yes** |
| `RehearsalRun` CR | **Never** (field removed in v1.5.1) | **Never** |

Run identity: `{namespace}-{name}-{uid8}-g{generation}` — Spec changes create a new run; delete/recreate does not collide with old generations.

---

## Quick start

```bash
git clone https://github.com/justrunme/architecture-rehearsal.git
cd architecture-rehearsal
make demo && make e2e
make build && ./bin/rehearsal version   # 1.8.4
```

### Offline iron path

```bash
./bin/rehearsal snapshot k8s --dir examples/e2e-pipeline/cluster-dump --out baseline.json
./bin/rehearsal change manifests --baseline baseline.json \
  --dir examples/e2e-pipeline/rendered-chart --namespace payments --out change.json
./bin/rehearsal analyze --baseline baseline.json --change change.json --out out --quiet
# exit 3 = block

./bin/rehearsal snapshot k8s --dir examples/e2e-pipeline/observed-dump \
  --phase observed --meta examples/e2e-pipeline/observed-meta.json --out observed.json
./bin/rehearsal verify --report out/latest-report.json --observed observed.json \
  --baseline baseline.json --change change.json

# evidence chain (also written by analyze as out/*/evidence-chain.json)
./bin/rehearsal evidence chain --baseline baseline.json --change change.json \
  --report out/latest-report.json --observed observed.json --out out/chain.json

export REHEARSAL_HMAC_SECRET="$(openssl rand -hex 32)"
./bin/rehearsal evidence sign-dsse --chain out/latest-chain.json --out out/evidence-dsse.json
./bin/rehearsal evidence verify-dsse --envelope out/evidence-dsse.json
```

### Full run lifecycle

```bash
./bin/rehearsal run execute \
  --baseline baseline.json --change change.json --observed observed.json \
  --out out/run.json
```

### Control plane API

```bash
export REHEARSAL_API_TOKEN="$(openssl rand -hex 32)"
export REHEARSAL_API_ORG=my-org

./bin/rehearsal serve --addr :8080 --workdir "$PWD" \
  --db "$PWD/data/rehearsal.db" --blob "$PWD/data/blobs" --async --workers 2

curl -H "Authorization: Bearer $REHEARSAL_API_TOKEN" http://127.0.0.1:8080/v1/version
curl -H "Authorization: Bearer $REHEARSAL_API_TOKEN" http://127.0.0.1:8080/v1/metrics
```

Postgres: set `REHEARSAL_DATABASE_URL` (always wins over `--db`).  
Non-durable local only: `serve --memory --insecure-dev` (still needs `--workdir`).

### Helm + operator

```bash
helm upgrade --install rehearsal deploy/helm/architecture-rehearsal \
  --set api.token="$(openssl rand -hex 32)" \
  --set image.tag=1.8.4 \
  --set operator.enabled=true \
  --set operator.image.tag=1.8.4
# CRD from chart crds/; NetworkPolicy off by default
kubectl get crd rehearsalruns.rehearsal.io
```

Images (multi-arch `linux/amd64` + `linux/arm64`):

- `ghcr.io/justrunme/architecture-rehearsal:1.8.4`
- `ghcr.io/justrunme/architecture-rehearsal-operator:1.8.4`

Manifests: `kubectl apply -k config/operator/` · docs: [docs/operator.md](docs/operator.md) · security: [docs/operator-security.md](docs/operator-security.md).

---

## Capability matrix

| Area | Status |
| ---- | ------ |
| Offline K8s graph collect + edges | **Supported** |
| Fail-closed YAML | **Supported** |
| Causal verify (no global Pending free-pass) | **Supported** |
| Evidence digests + chain | **Supported** |
| DSSE-style sign (HMAC / Ed25519) | **Supported** (not full Sigstore) |
| RehearsalRun lifecycle + async jobs | **Supported** |
| Policy gate (approve/warn/block/unknown) | **Supported** |
| Control plane HTTP API | **Supported** (token + optional OIDC/JWKS) |
| Durable SQL store | **Supported** (SQLite + Postgres) |
| Content-addressed blobs | **Supported** (local FS); S3-compatible via AWS SDK v2 SigV4 + path-style |
| Job / Audit APIs | **Supported** |
| Hierarchical RBAC + bearer auth | **Supported** (org-scoped) |
| GitHub/GitLab commit status | **Supported** (`rehearsal status`) |
| Calibration engine | **Supported** (org-scoped SQL) |
| Live controller-runtime operator | **Supported** (Helm CRDs, multi-arch GHCR, Kind E2E) |
| Multi-tenant SaaS | **Not supported** (self-hosted multi-org yes) |
| LLM in risk path | **Not supported** |

---

## Exit codes

| Code | Meaning |
| ---: | ------- |
| 0 | approve / verified |
| 1 | warn / diverged |
| 2 | usage / authz |
| 3 | block |
| 4 | unknown / inconclusive |
| 5 | internal error |

---

## Documentation

| Doc | Description |
| --- | ----------- |
| [docs/README.md](docs/README.md) | Documentation index |
| [docs/operator.md](docs/operator.md) | Kubernetes operator install & status |
| [docs/operator-security.md](docs/operator-security.md) | Trust boundary & least privilege |
| [docs/api.md](docs/api.md) | Control plane HTTP API |
| [docs/threat-model.md](docs/threat-model.md) | Threat model |
| [docs/security.md](docs/security.md) | Security notes |
| [docs/slo.md](docs/slo.md) | Service level objectives |
| [docs/runbooks/operations.md](docs/runbooks/operations.md) | Ops runbooks |
| [docs/upgrade.md](docs/upgrade.md) | Upgrade notes |
| [docs/adr/0001-decision-model.md](docs/adr/0001-decision-model.md) | Decision model ADR |
| [CHANGELOG.md](CHANGELOG.md) | Release history |

---

## Author

Andrey Lesnikov — Senior DevOps & AI Platform Engineer  
[https://orcid.org/0009-0004-7583-4314](https://orcid.org/0009-0004-7583-4314)

## License

Apache-2.0
