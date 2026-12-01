# Build stage: compile the API to a single static binary.
FROM golang:1.23-bookworm AS build

WORKDIR /src

# Download dependencies first, so this layer is cached when only code changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
# CGO_ENABLED=0: pure Go build, no C compiler or pkg-config needed.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /smulpad .


# Run stage: small image with only what the API needs at runtime.
FROM debian:bookworm-slim

# osmium-tool filters the OSM data on the first start;
# ca-certificates is needed to download it over HTTPS.
RUN apt-get update \
    && apt-get install -y --no-install-recommends osmium-tool ca-certificates \
    && rm -rf /var/lib/apt/lists/*

# Run as a normal user instead of root.
RUN useradd --create-home --uid 1000 smulpad
WORKDIR /app
RUN mkdir data && chown smulpad:smulpad data
USER smulpad

COPY --from=build /smulpad /usr/local/bin/smulpad

# The OSM data lives in /app/data; mount a volume there to keep it.
VOLUME /app/data
EXPOSE 8080

CMD ["smulpad"]
