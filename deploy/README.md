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

## Server secrets

The compose `app` service reads an optional env file at `/etc/event-seats/app.env`
(mode 600, owned by root, outside the repo so rollouts never touch it):

```sh
ADMIN_PASSWORD=...                 # enables admin login on /admin and the write APIs
SMTP_URL=smtp://user:pass@host:587 # mail for cancel links; unset = mail disabled
MAIL_FROM=seats@example.com
PUBLIC_BASE_URL=https://seats.mashallow.cloud
```

Without the file the app still runs: admin login answers 503 and every admin
write answers 401 (fail closed), and cancel-link mail is off. After editing the
file run `docker compose -f docker-compose.yml -f docker-compose.override.yml up -d`
on the instance (the one-minute rollout timer does not restart containers whose
image did not change).
