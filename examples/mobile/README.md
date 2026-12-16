# Kumo Rail

A Fyne mobile example of keeping a previously loaded train ticket visible during a failed platform check.

Run the Fyne mobile preview from the repository root on macOS with Go 1.22 or later and the [Fyne development prerequisites](https://docs.fyne.io/started/quick/).

```sh
go -C examples/mobile run -tags mobile .
```

Select **Show ticket**, **Retry connection**, then **Back to trip**. The ticket stays visible and the departure platform changes from 16 to 18. Restart the preview to repeat the simulated outage.

[English guide](../../docs/mobile.en-US.md) · [简体中文](../../docs/mobile.zh-CN.md) · [Fyne mobile preview recording](../../assets/soroi-mobile.gif)
