# Kumo Rail

Browse Enoden departures from Fujisawa to Kamakura, inspect the stops and save a train. The Fyne app uses a local timetable and keeps bookmarks in memory for the current session.

## Run the mobile preview

On macOS, install Go 1.22 or later and the [Fyne development prerequisites](https://docs.fyne.io/started/quick/). Run from the repository root.

```sh
go -C examples/mobile run -tags mobile .
```

Scroll to the end of the first five trains. Open **09:00**, tap **Save train**, then **Back**. The star appears beside 09:00. Switch to **Saved (1)** and back to **Departures** to resume browsing at the same position.

[English guide](../../docs/mobile.en-US.md) · [简体中文](../../docs/mobile.zh-CN.md) · [Fyne mobile preview recording](../../assets/soroi-mobile.gif)

## Search for a destination

Run the independent [destination picker](search/) from the repository root.

```sh
go -C examples/mobile run -tags mobile ./search
```

Type **Kama**, pause for results, then complete **Kamakura**. Delete the last four letters to revisit **Kama**. Select **Kamakura** in **Kanagawa** to set the destination for this session. The timetable remains a separate example.

The picker sends search terms to [Open-Meteo](https://open-meteo.com/en/docs/geocoding-api) for Japanese locations from [GeoNames](https://www.geonames.org/). Live searches require internet access. The tests run locally.

[Fyne mobile preview recording](../../assets/soroi-mobile-search.gif)
