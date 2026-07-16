# syntax=docker/dockerfile:1

FROM golang:1.24-bookworm AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=1 go build -trimpath -ldflags="-s -w" -o /out/quick_match .

FROM debian:bookworm-slim

RUN apt-get update \
	&& apt-get install -y --no-install-recommends ca-certificates tzdata \
	&& rm -rf /var/lib/apt/lists/* \
	&& groupadd --system quick_match \
	&& useradd --system --gid quick_match --home-dir /var/lib/quick_match --create-home quick_match

COPY --from=build /out/quick_match /usr/local/bin/quick_match

USER quick_match
WORKDIR /var/lib/quick_match

ENTRYPOINT ["quick_match"]
CMD ["--help"]

