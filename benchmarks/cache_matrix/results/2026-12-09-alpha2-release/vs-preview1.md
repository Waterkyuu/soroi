# Preview 2 compared with preview 1

Baseline: `c237312c72b248f1f7f9ab36524702ddeb1a00af`. Candidate source: `49e54f0eaab4318d1870434a8db23a5f1729e199`.

Measured on 2026-12-09 with Go 1.27.1, macOS 14.6/darwin-arm64, Apple M3 Pro.
Four alternating 300 ms samples per build and case; midpoint median and observed min-max ranges. No claim of statistical significance.

**API boundary:** Get compares retained-value lookup tasks: the baseline calls legacy Client.Get (a full Snapshot) and extracts Data/HasData; the candidate calls the new Client.Get returning (any, bool). GetState compares the full-state operation using legacy Client.Get versus candidate Client.GetState. The shared harness and tiny version-specific adapters are archived; adapters may inline. Mixed alternates Set and value lookup; one operation is one public call, not a Set/Get pair.

The 48 Get/Set/Mixed cases are supplemented by 16 full-state GetState cases. One shared hot key or 1,024 preloaded string keys; one or eight workers. MaxAge/GCTime are one hour, MaxEntries=1,024. Timing excludes setup, warm-up and final verification. No expiration or eviction occurs. Parallel ns/op measures aggregate throughput rather than individual latency. Integer allocs/op may truncate Mixed allocations.

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Get/Keys=1/Default | 105.4 (103.8–114.5) | 22.235 (20.1–23.52) | -78.9% | 0 | 0 | 0 | 0 |
| Get/Keys=1/Default-8 | 123.8 (119.6–126.5) | 3.8455 (3.392–3.985) | -96.9% | 0 | 0 | 0 | 0 |
| Get/Keys=1/GCTime | 386.3 (380.7–415.9) | 38.555 (36.15–40.69) | -90.0% | 208 | 0 | 4 | 0 |
| Get/Keys=1/GCTime-8 | 498.85 (497.2–499.5) | 79.595 (77.74–81.21) | -84.0% | 208 | 0 | 4 | 0 |
| Get/Keys=1/MaxAge | 175.5 (171.7–193) | 53.31 (52.03–62.27) | -69.6% | 0 | 0 | 0 | 0 |
| Get/Keys=1/MaxAge-8 | 301.55 (300.1–305.8) | 9.2215 (8.868–12.54) | -96.9% | 0 | 0 | 0 | 0 |
| Get/Keys=1/MaxEntries | 472.1 (466.3–483.9) | 95.405 (92.32–97.6) | -79.8% | 0 | 0 | 0 | 0 |
| Get/Keys=1/MaxEntries-8 | 679.15 (675.5–686.9) | 229.25 (215.7–248.1) | -66.2% | 0 | 0 | 0 | 0 |
| Get/Keys=1024/Default | 110.15 (108.4–117.4) | 30.86 (30.29–31.09) | -72.0% | 0 | 0 | 0 | 0 |
| Get/Keys=1024/Default-8 | 26.705 (25.73–29.52) | 4.87 (4.795–5.126) | -81.8% | 0 | 0 | 0 | 0 |
| Get/Keys=1024/GCTime | 496.45 (477.4–507) | 47.025 (45.79–49.97) | -90.5% | 213 | 0 | 4 | 0 |
| Get/Keys=1024/GCTime-8 | 174.45 (159–190.6) | 8.9385 (8.336–10) | -94.9% | 208 | 0 | 4 | 0 |
| Get/Keys=1024/MaxAge | 182.6 (179.8–189.2) | 62.595 (62.01–64.41) | -65.7% | 0 | 0 | 0 | 0 |
| Get/Keys=1024/MaxAge-8 | 58.64 (57.39–69.87) | 10.67 (10.21–11.08) | -81.8% | 0 | 0 | 0 | 0 |
| Get/Keys=1024/MaxEntries | 501.65 (481.3–516.7) | 111.25 (107.6–115) | -77.8% | 0 | 0 | 0 | 0 |
| Get/Keys=1024/MaxEntries-8 | 740.65 (738–743.8) | 284.45 (279.3–288.6) | -61.6% | 0 | 0 | 0 | 0 |
| GetState/Keys=1/Default | 105.45 (103.1–110.5) | 105.85 (104–108.6) | +0.4% | 0 | 0 | 0 | 0 |
| GetState/Keys=1/Default-8 | 132.35 (123.1–139.4) | 120.85 (110.5–137.3) | -8.7% | 0 | 0 | 0 | 0 |
| GetState/Keys=1/GCTime | 424.95 (396.1–447.6) | 160.5 (157.6–165.6) | -62.2% | 208 | 0 | 4 | 0 |
| GetState/Keys=1/GCTime-8 | 515.75 (505.7–547.7) | 296.25 (256.9–301.3) | -42.6% | 208 | 0 | 4 | 0 |
| GetState/Keys=1/MaxAge | 175 (172.5–177.8) | 186.05 (178.3–191.1) | +6.3% | 0 | 0 | 0 | 0 |
| GetState/Keys=1/MaxAge-8 | 305.1 (301.1–310.7) | 302.5 (292.3–303.5) | -0.9% | 0 | 0 | 0 | 0 |
| GetState/Keys=1/MaxEntries | 505.05 (462.1–541.3) | 178.4 (173.4–191.9) | -64.7% | 0 | 0 | 0 | 0 |
| GetState/Keys=1/MaxEntries-8 | 683.15 (674.6–711.3) | 302.1 (299.4–313.3) | -55.8% | 0 | 0 | 0 | 0 |
| GetState/Keys=1024/Default | 116.4 (112–120.2) | 120.4 (117.5–149.3) | +3.4% | 0 | 0 | 0 | 0 |
| GetState/Keys=1024/Default-8 | 27.095 (26.53–32.27) | 29.45 (27.85–39.59) | +8.7% | 0 | 0 | 0 | 0 |
| GetState/Keys=1024/GCTime | 510.25 (496.2–520.9) | 171.15 (165.9–179.3) | -66.5% | 208 | 0 | 4 | 0 |
| GetState/Keys=1024/GCTime-8 | 178.2 (163–210.2) | 65.825 (54.94–76.75) | -63.1% | 208 | 0 | 4 | 0 |
| GetState/Keys=1024/MaxAge | 183.75 (183.6–200.6) | 203.65 (195.8–227.8) | +10.8% | 0 | 0 | 0 | 0 |
| GetState/Keys=1024/MaxAge-8 | 59.245 (57.7–67.26) | 66.1 (61.01–76.47) | +11.6% | 0 | 0 | 0 | 0 |
| GetState/Keys=1024/MaxEntries | 498.8 (484.4–527.5) | 206.5 (200.6–214.1) | -58.6% | 0 | 0 | 0 | 0 |
| GetState/Keys=1024/MaxEntries-8 | 746.15 (741.9–747.5) | 308.1 (302.8–313.6) | -58.7% | 0 | 0 | 0 | 0 |
| Mixed/Keys=1/Default | 95.985 (93.23–96.25) | 72.07 (70.66–81.96) | -24.9% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1/Default-8 | 150.9 (147.3–153.2) | 136.8 (118–139.9) | -9.3% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1/GCTime | 405.6 (398–442) | 95.295 (92.73–101.9) | -76.5% | 208 | 32 | 4 | 0 |
| Mixed/Keys=1/GCTime-8 | 479.85 (474.7–482.2) | 153.2 (134.6–174.4) | -68.1% | 208 | 32 | 4 | 0 |
| Mixed/Keys=1/MaxAge | 137.4 (131.1–142.9) | 88.535 (86.74–96.82) | -35.6% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1/MaxAge-8 | 290.45 (287–295.1) | 160.25 (152.5–171) | -44.8% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1/MaxEntries | 463.1 (447.2–482.8) | 120.5 (118.4–125) | -74.0% | 0 | 0 | 0 | 0 |
| Mixed/Keys=1/MaxEntries-8 | 663 (657.1–672.6) | 275.05 (269.1–279.8) | -58.5% | 0 | 0 | 0 | 0 |
| Mixed/Keys=1024/Default | 99.785 (97.57–108.9) | 85.295 (81.43–87.78) | -14.5% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1024/Default-8 | 40.58 (40.37–45.25) | 32.675 (28.81–39.76) | -19.5% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1024/GCTime | 484.55 (456.3–529.3) | 117.6 (111.7–122.9) | -75.7% | 208 | 32 | 4 | 0 |
| Mixed/Keys=1024/GCTime-8 | 161.1 (150.9–181.3) | 42.85 (37.3–52.58) | -73.4% | 208 | 32 | 4 | 0 |
| Mixed/Keys=1024/MaxAge | 141.3 (135.9–157.8) | 105.5 (99.56–109.2) | -25.3% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1024/MaxAge-8 | 48.2 (42.41–58.91) | 39.25 (35.67–42.18) | -18.6% | 0 | 32 | 0 | 0 |
| Mixed/Keys=1024/MaxEntries | 480.15 (467.2–493) | 136.05 (126.4–152) | -71.7% | 0 | 0 | 0 | 0 |
| Mixed/Keys=1024/MaxEntries-8 | 710.4 (700.5–714.8) | 266.4 (241–267.9) | -62.5% | 0 | 0 | 0 | 0 |
| Set/Keys=1/Default | 74.83 (73.04–81.19) | 118.1 (114.1–135.3) | +57.8% | 0 | 64 | 0 | 1 |
| Set/Keys=1/Default-8 | 221.65 (219.9–222.4) | 227.65 (225.8–234) | +2.7% | 0 | 64 | 0 | 1 |
| Set/Keys=1/GCTime | 402.25 (368.5–410.6) | 155.15 (146.2–166.3) | -61.4% | 208 | 64 | 4 | 1 |
| Set/Keys=1/GCTime-8 | 439.55 (437.8–441.7) | 224.65 (217.6–240.5) | -48.9% | 208 | 64 | 4 | 1 |
| Set/Keys=1/MaxAge | 79.53 (78–81.89) | 114.35 (114.2–117.9) | +43.8% | 0 | 64 | 0 | 1 |
| Set/Keys=1/MaxAge-8 | 227.25 (225.5–230.6) | 232.9 (229.5–241.6) | +2.5% | 0 | 64 | 0 | 1 |
| Set/Keys=1/MaxEntries | 439.35 (425.7–440.3) | 136.45 (134.9–141.6) | -68.9% | 0 | 0 | 0 | 0 |
| Set/Keys=1/MaxEntries-8 | 625.2 (614.8–693.1) | 269.15 (258.1–272.9) | -56.9% | 0 | 0 | 0 | 0 |
| Set/Keys=1024/Default | 85.99 (81.07–87.67) | 133 (129.6–149.5) | +54.7% | 0 | 64 | 0 | 1 |
| Set/Keys=1024/Default-8 | 36.82 (33.44–43.45) | 55.735 (51.63–59.99) | +51.4% | 0 | 64 | 0 | 1 |
| Set/Keys=1024/GCTime | 489.6 (487.5–507.3) | 177.2 (170.9–199.1) | -63.8% | 208 | 64 | 4 | 1 |
| Set/Keys=1024/GCTime-8 | 172.95 (160.7–182.7) | 70.89 (65.26–117.7) | -59.0% | 208 | 64 | 4 | 1 |
| Set/Keys=1024/MaxAge | 89.08 (85.86–90.6) | 133.65 (130.9–141.9) | +50.0% | 0 | 64 | 0 | 1 |
| Set/Keys=1024/MaxAge-8 | 38.63 (36.12–40.49) | 58.11 (54.19–63.9) | +50.4% | 0 | 64 | 0 | 1 |
| Set/Keys=1024/MaxEntries | 460.65 (450.6–473) | 154.35 (152.5–180.7) | -66.5% | 0 | 0 | 0 | 0 |
| Set/Keys=1024/MaxEntries-8 | 692.9 (687.8–696) | 272.45 (270–280) | -60.7% | 0 | 0 | 0 | 0 |
