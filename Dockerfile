# SPDX-License-Identifier: MIT
# Version: 1.0.0
#
# Builds the relay server with its web interface built in. The data folder
# (configuration, generated application key and SQLite database) lives in
# the /data volume and is created on first start.

FROM node:24-bookworm-slim AS interface
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM golang:1.27-bookworm AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=interface /src/public ./internal/webassets/public
ARG VERSION=dev
RUN rm -f internal/webassets/public/hot && \
    CGO_ENABLED=0 go build -trimpath -tags release \
    -ldflags "-s -w -X app/internal/buildinfo.Version=${VERSION}" -o /agent-relay . && \
    mkdir -p /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /agent-relay /agent-relay
COPY --from=server --chown=nonroot:nonroot /data /data
ENV AGENT_RELAY_HOME=/data
VOLUME ["/data"]
EXPOSE 8000
ENTRYPOINT ["/agent-relay"]
CMD ["serve", "--host", "0.0.0.0", "--port", "8000"]
