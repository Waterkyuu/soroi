# Kumo Rail timetable and destination search

[简体中文](mobile.zh-CN.md)

Kumo Rail lets passengers compare departures from Fujisawa to Kamakura. They can check a train’s stops, save it and resume browsing without reloading the timetable.

## Run the preview

The [mobile example](../examples/mobile/) uses Fyne v2.8.3 in a separate Go module. On macOS, install Go 1.22 or later and the [Fyne development prerequisites](https://docs.fyne.io/started/quick/). Run from the repository root.

```sh
go -C examples/mobile run -tags mobile .
```

The timetable and save service run locally. The times are illustrative. Restarting the app clears the saved trains.

| Action | Expected result | Timetable requests so far |
| --- | --- | ---: |
| Open **Departures** | Five trains appear, from 08:00 to 08:48. | 1 |
| Scroll to the bottom | Five more trains appear, starting at 09:00. | 2 |
| Open **09:00** and tap **Save train** | The button shows **Saved · Syncing…** immediately. | 2 |
| Tap **Back** | The list stays in place with a blue star beside 09:00. | 2 |
| Switch to **Saved (1)** and back to **Departures** | The filter shows only 09:00. The full list returns to the same position. | 2 |

<img src="../assets/soroi-mobile.gif" width="320" alt="Fyne mobile preview showing the next departures, the 09:00 train and the saved list" />

Recorded in Fyne’s mobile preview on macOS. The request count covers timetable reads only. Saving a train makes a separate write.

## Pagination and bookmarks

[The journey](../examples/mobile/journey.go) keeps one `soroi.InfiniteQuery` subscription open across both screens. Near the bottom of the list, `FetchNextPage` uses the next cursor to append departures. The sample has three pages. A failed append leaves the existing trains visible and offers **Retry**.

[The UI](../examples/mobile/screen.go) remembers the scroll offset and filters the loaded pages locally. It displays a pending bookmark immediately while `soroi.Mutation` runs. On success, the mutation callback stores the confirmed value with `soroi.Set`. On failure, the UI removes the pending change, reads the previous value with `soroi.Get` and displays an error.

## Live destination search

Run the [destination picker](../examples/mobile/search/) independently of the sample timetable.

```sh
go -C examples/mobile run -tags mobile ./search
```

Type **Kama** and continue to **Kamaku** while the first request is in flight. Finish **Kamakura** before the second response arrives. Once the results appear, clear the field and type **Kamakura** again. Select the city in **Kanagawa**. The selection lasts until the app closes and leaves the timetable unchanged.

<img src="../assets/soroi-mobile-search.gif" width="380" alt="Two searches are canceled, Kamakura returns 200 OK and the next search for Kamakura hits the cache" />

The **Request activity** panel appears only in the recording. It replays the [captured events](../assets/soroi-mobile-search.csv) in sync with the preview. The bars start at the first call to `http.Client.Do` for each term. The time axis starts with the first HTTP request. The trace records microseconds from the start of the recording.

- **Kama** and **Kamaku** both reached `httptrace.WroteRequest` before the next edit. Each HTTP call returned `context canceled`, and soroi discarded the result with `ReasonCancel`. This confirms client-side cancellation. The server may still have processed the request.
- **Kamakura** returned **200 OK**. Repeating the search produced `EventCacheHit` without a fourth HTTP request.

Edits during the debounce interval send no HTTP request and do not count toward the totals. Faster responses may finish before cancellation on another run.

The recording uses Fyne’s mobile preview on macOS. Search terms go to the [Open-Meteo geocoding API](https://open-meteo.com/en/docs/geocoding-api), which uses [GeoNames](https://www.geonames.org/) data. Suggestions are local. Live results require internet access and may change. **Try again** repeats a failed search.

[The picker](../examples/mobile/search/search.go) trims whitespace and lowercases each term before using it as a `soroi.Query` key. Two characters trigger an exact search. Longer terms allow prefix matches. The [loader](../examples/mobile/search/places.go) waits 250 ms before sending a request. Fresh results bypass that wait for five minutes.

Changing the term closes the previous subscription. The picker owns its client, so it can also call `Client.Cancel` on the old key to stop the timer or HTTP request. That call affects all consumers of the key on that client. A callback already queued on the UI thread checks that its query handle is still active before drawing.

## Verify the example

Run the interaction tests, including a rejected save, without opening a window.

```sh
go -C examples/mobile test -race -tags ci ./...
```
