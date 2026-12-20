# event-seats deploy

## Build and run on staging (build host)

The Docker image is built on the build host, then the cluster is updated
with kustomize. Rancher Desktop serves locally built images to its k3s
cluster, so no registry is involved.

```sh
# from the repo root on the build host
docker build -t event-seats:latest .
docker pull postgres:16

kubectl apply -n event-seats -k deploy/k8s
kubectl rollout status -n event-seats deploy/event-seats
```

Then check `http://<host>/api/health` (or port-forward `service/event-seats`).

## Local dev (Docker only, no cluster)

```sh
docker compose up --build
```

Serves on http://localhost:8080 with a `postgres:16` sidecar. Values mirror
`.env.example`, with the db host pointing at the compose service instead of
localhost.

## Render

`render.yaml` defines one free-plan docker web service from the root
Dockerfile with `DATABASE_URL` set by hand (`sync: false`) and
`healthCheckPath: /api/health`.

## Cluster notes

- `deploy/k8s` is namespace-agnostic; the namespace is whatever `-n` gets.
- Config comes from the `seats-config` ConfigMap (`DATABASE_URL`, `PORT`);
  no Secrets are used.
- Postgres is a single-replica StatefulSet with an emptyDir data volume for
  staging; switch to a PVC when durable storage matters.