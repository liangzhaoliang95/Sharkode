FROM golang:1.26-bookworm AS build
WORKDIR /src/Cloud
COPY Cloud/go.mod Cloud/go.sum ./
RUN go mod download
COPY Cloud/ ./
RUN CGO_ENABLED=0 go build -trimpath -o /out/cloud .
WORKDIR /src/Peer
COPY Peer/go.mod Peer/go.sum ./
COPY Peer/internal/natbehavior/ ./internal/natbehavior/
COPY Peer/cmd/stun/ ./cmd/stun/
RUN CGO_ENABLED=0 go build -trimpath -o /out/stun ./cmd/stun

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates python3 \
    && rm -rf /var/lib/apt/lists/* && install -d -o 10002 -g 10002 -m 0700 /state
RUN install -d -o 10001 -g 10001 -m 0755 /node-address
COPY --from=build /out/ /usr/local/bin/
COPY Web/ /opt/sharkode/web/
COPY deploy/init-admin.py /opt/init-admin.py
USER 10002:10002
CMD ["cloud"]
