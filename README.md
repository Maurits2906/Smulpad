<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="smulpad-logo-dark.png">
    <img src="smulpad-logo.png" alt="Smulpad logo" width="300">
  </picture>
</p>

<h1 align="center">Smulpad</h1>

Smulpad is een API geschreven in Go die op basis van je locatie de dichtstbijzijnde restaurants zoekt. Stuur je coördinaten mee en Smulpad geeft een lijst met restaurants in de buurt terug, gesorteerd op afstand.

<p align="center">
  <img src="mascotte.png" alt="Smulpad-mascotte: een Go-gopher die een hamburger eet" width="250">
</p>

## Lokaal starten

Nodig: [Go](https://go.dev/dl/) 1.23+ en [osmium-tool](https://osmcode.org/osmium-tool/) (`brew install go osmium-tool`).

```sh
CGO_ENABLED=0 go run .
```

De eerste start downloadt de kaart van België en duurt ongeveer 25 minuten. Daarna start de API in enkele seconden.

Probeer het uit:

```sh
curl "http://localhost:8080/food/foot?lat=50.8467&lon=4.3525"
```

Alle endpoints staan in de Swagger-docs: [http://localhost:8080/docs](http://localhost:8080/docs)

## Deploy Docker

Nodig: [Docker](https://www.docker.com/products/docker-desktop/).

```sh
docker compose up --build
```

De kaartdata komt in de map `data/` op je computer. Heb je Smulpad al eens lokaal gestart, dan gebruikt Docker die data meteen; anders volgt eerst de download van ongeveer 25 minuten.

De data wordt elke dag automatisch opnieuw opgehaald, terwijl de API blijft draaien. Het tijdstip stel je in met `DATA_REFRESH_TIME` (bv. `"04:00"`) in `compose.yaml`; de tijdzone met `TZ`. Laat `DATA_REFRESH_TIME` leeg om dit uit te zetten.

De API is alleen bereikbaar vanaf de computer waarop Docker draait. Zet er een reverse proxy met HTTPS voor om Smulpad online te zetten. Die proxy moet het IP-adres van de bezoeker achteraan in de header `X-Forwarded-For` zetten. Stel met `TRUSTED_PROXIES` in `compose.yaml` in welke proxy's vertrouwd worden, zodat de limiet per bezoeker geldt.
