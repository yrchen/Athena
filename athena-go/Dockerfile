FROM golang:1.27.4-bookworm AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
COPY internal ./internal
COPY fixtures ./fixtures
RUN CGO_ENABLED=1 go build -trimpath -o /out/athena .

FROM debian:bookworm-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends openssh-client \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --gid 10001 athena \
    && useradd --uid 10001 --gid athena --create-home athena \
    && install -d -m 0700 -o athena -g athena /data

COPY --from=build /out/athena /usr/local/bin/athena
COPY --chmod=0755 docker-entrypoint.sh /usr/local/bin/athena-entrypoint

USER athena
WORKDIR /data

EXPOSE 2323 2222 8080

ENTRYPOINT ["/usr/local/bin/athena-entrypoint"]
CMD ["serve"]
