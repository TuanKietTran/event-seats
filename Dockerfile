# syntax=docker/dockerfile:1

# Build-time tool versions. Defaults must match .nvmrc and api/go.mod
# (verified by `make check-versions`) so `docker compose up --build` works
# without Make.
ARG NODE_VERSION=26
ARG GO_VERSION=1.27.5

# Web build stage. The api binary embeds web/dist (go:embed in the api package),
# so this stage produces web/dist for the build stage to pick up.
#
# WITH_WEB (default true) guards the web build. Pass WITH_WEB=false to skip the
# frontend build and stage an empty web/dist so the build stage copy resolves.
FROM node:${NODE_VERSION} AS web-build
ARG WITH_WEB=true
WORKDIR /src
COPY . .
RUN if [ "$WITH_WEB" = "true" ]; then \
      make build-web; \
    else \
      echo "WITH_WEB=false: skipping web build"; \
      rm -rf web/dist && mkdir -p web/dist; \
    fi

# API build stage. web/dist is copied into the embedded webui package so the
# single Go binary serves both /api and the frontend. Matches make embed-web / build-api.
FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY . .
COPY --from=web-build /src/web/dist api/internal/webui/dist
WORKDIR /src/api
RUN CGO_ENABLED=0 go build -o /seats ./cmd/api

# Runtime: distroless static (no shell, no packages beyond the binary),
# nonroot user, app listens on $PORT (default 8080, see config.Load).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /seats /seats
EXPOSE 8080
ENV PORT=8080
ENTRYPOINT ["/seats"]
