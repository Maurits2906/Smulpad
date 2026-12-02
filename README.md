<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="smulpad-logo-dark.png">
    <img src="smulpad-logo.png" alt="Smulpad logo" width="300">
  </picture>
</p>

<h1 align="center">Smulpad</h1>

Smulpad is an API written in Go that finds the nearest restaurants based on your location. Send your coordinates and Smulpad returns a list of nearby restaurants, sorted by distance.

<p align="center">
  <img src="mascotte.png" alt="Smulpad mascot: a Go gopher eating a hamburger" width="250">
</p>

## Run locally

Requirements: [Go](https://go.dev/dl/) 1.23+ and [osmium-tool](https://osmcode.org/osmium-tool/) (`brew install go osmium-tool`).

```sh
CGO_ENABLED=0 go run .
```

The first start downloads the map of Belgium and takes about 25 minutes. After that, the API starts in a few seconds.

Try it out:

```sh
curl "http://localhost:8080/food/foot?lat=50.8467&lon=4.3525"
```

All endpoints are listed in the Swagger docs: [http://localhost:8080/docs](http://localhost:8080/docs)

## Deploy with Docker

Requirements: [Docker](https://www.docker.com/products/docker-desktop/).

```sh
docker compose up --build
```

The map data is stored in the `data/` folder on your computer. If you have already run Smulpad locally, Docker uses that data right away; otherwise the download of about 25 minutes comes first.

The data is downloaded again automatically every day, while the API keeps running. Set the time with `DATA_REFRESH_TIME` (e.g. `"04:00"`) in `compose.yaml`, and the time zone with `TZ`. Leave `DATA_REFRESH_TIME` empty to turn this off.

The API is only reachable from the computer Docker runs on. To put Smulpad online, place a reverse proxy with HTTPS in front of it. The proxy must add the visitor's IP address to the end of the `X-Forwarded-For` header. Use `TRUSTED_PROXIES` in `compose.yaml` to set which proxies are trusted, so that the rate limit applies per visitor.
