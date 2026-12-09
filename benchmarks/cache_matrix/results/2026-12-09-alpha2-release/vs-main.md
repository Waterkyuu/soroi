# Preview 2 compared with main

Baseline: `014706961a413460d1ad181c7e03eb1f16f9adf7`. Candidate source: `49e54f0eaab4318d1870434a8db23a5f1729e199`.

Measured on 2026-12-09 with Go 1.27.1, macOS 14.6/darwin-arm64, Apple M3 Pro.
Four alternating 300 ms samples per build and case; midpoint median and observed min-max ranges. No claim of statistical significance.

**API boundary:** Get compares retained-value lookup tasks: the baseline calls legacy Client.Get (a full Snapshot) and extracts Data/HasData; the candidate calls the new Client.Get returning (any, bool). GetState compares the full-state operation using legacy Client.Get versus candidate Client.GetState. The shared harness and tiny version-specific adapters are archived; adapters may inline. Mixed alternates Set and value lookup; one operation is one public call, not a Set/Get pair.

The 48 Get/Set/Mixed cases are supplemented by 16 full-state GetState cases. One shared hot key or 1,024 preloaded string keys; one or eight workers. MaxAge/GCTime are one hour, MaxEntries=1,024. Timing excludes setup, warm-up and final verification. No expiration or eviction occurs. Parallel ns/op measures aggregate throughput rather than individual latency. Integer allocs/op may truncate Mixed allocations.

| Case | Before ns/op (range) | After ns/op (range) | Time change | Before B/op | After B/op | Before allocs/op | After allocs/op |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Get/Keys=1/Default | 215.7 (213.1–223.9) | 22.235 (20.1–23.52) | -89.7% | 1 | 0 | 1 | 0 |
| Get/Keys=1/Default-8 | 322.8 (317.3–326.9) | 3.8455 (3.392–3.985) | -98.8% | 1 | 0 | 1 | 0 |
| Get/Keys=1/GCTime | 454.4 (441.2–492.1) | 38.555 (36.15–40.69) | -91.5% | 209 | 0 | 5 | 0 |
| Get/Keys=1/GCTime-8 | 589.1 (580.9–595.1) | 79.595 (77.74–81.21) | -86.5% | 209 | 0 | 5 | 0 |
| Get/Keys=1/MaxAge | 278.1 (272.7–292.9) | 53.31 (52.03–62.27) | -80.8% | 1 | 0 | 1 | 0 |
| Get/Keys=1/MaxAge-8 | 394.95 (391.5–400.6) | 9.2215 (8.868–12.54) | -97.7% | 1 | 0 | 1 | 0 |
| Get/Keys=1/MaxEntries | 241.85 (239.1–282.5) | 95.405 (92.32–97.6) | -60.6% | 1 | 0 | 1 | 0 |
| Get/Keys=1/MaxEntries-8 | 355.65 (350.3–363.1) | 229.25 (215.7–248.1) | -35.5% | 1 | 0 | 1 | 0 |
| Get/Keys=1024/Default | 235.35 (232.9–249.5) | 30.86 (30.29–31.09) | -86.9% | 1 | 0 | 1 | 0 |
| Get/Keys=1024/Default-8 | 367 (360.2–378) | 4.87 (4.795–5.126) | -98.7% | 1 | 0 | 1 | 0 |
| Get/Keys=1024/GCTime | 569.3 (555.9–606.9) | 47.025 (45.79–49.97) | -91.7% | 212.5 | 0 | 5 | 0 |
| Get/Keys=1024/GCTime-8 | 663.85 (659.2–672.2) | 8.9385 (8.336–10) | -98.7% | 209 | 0 | 5 | 0 |
| Get/Keys=1024/MaxAge | 294.55 (292.4–309.8) | 62.595 (62.01–64.41) | -78.7% | 1 | 0 | 1 | 0 |
| Get/Keys=1024/MaxAge-8 | 440.35 (433.9–442.8) | 10.67 (10.21–11.08) | -97.6% | 1 | 0 | 1 | 0 |
| Get/Keys=1024/MaxEntries | 263.15 (259.9–267.7) | 111.25 (107.6–115) | -57.7% | 1 | 0 | 1 | 0 |
| Get/Keys=1024/MaxEntries-8 | 409.3 (408–410.3) | 284.45 (279.3–288.6) | -30.5% | 1 | 0 | 1 | 0 |
| GetState/Keys=1/Default | 218.05 (215.6–220) | 105.85 (104–108.6) | -51.5% | 1 | 0 | 1 | 0 |
| GetState/Keys=1/Default-8 | 325.85 (321.1–328.9) | 120.85 (110.5–137.3) | -62.9% | 1 | 0 | 1 | 0 |
| GetState/Keys=1/GCTime | 478.3 (461.9–520) | 160.5 (157.6–165.6) | -66.4% | 209 | 0 | 5 | 0 |
| GetState/Keys=1/GCTime-8 | 598.85 (585.4–613.9) | 296.25 (256.9–301.3) | -50.5% | 209 | 0 | 5 | 0 |
| GetState/Keys=1/MaxAge | 277 (270.8–281.3) | 186.05 (178.3–191.1) | -32.8% | 1 | 0 | 1 | 0 |
| GetState/Keys=1/MaxAge-8 | 396.95 (395.2–414.1) | 302.5 (292.3–303.5) | -23.8% | 1 | 0 | 1 | 0 |
| GetState/Keys=1/MaxEntries | 246.25 (238.2–262.2) | 178.4 (173.4–191.9) | -27.6% | 1 | 0 | 1 | 0 |
| GetState/Keys=1/MaxEntries-8 | 356.4 (352.7–360.5) | 302.1 (299.4–313.3) | -15.2% | 1 | 0 | 1 | 0 |
| GetState/Keys=1024/Default | 239.3 (237.8–244.5) | 120.4 (117.5–149.3) | -49.7% | 1 | 0 | 1 | 0 |
| GetState/Keys=1024/Default-8 | 362.55 (357.8–364.3) | 29.45 (27.85–39.59) | -91.9% | 1 | 0 | 1 | 0 |
| GetState/Keys=1024/GCTime | 594.3 (580.8–644.7) | 171.15 (165.9–179.3) | -71.2% | 209 | 0 | 5 | 0 |
| GetState/Keys=1024/GCTime-8 | 682.15 (655.8–753.2) | 65.825 (54.94–76.75) | -90.4% | 209 | 0 | 5 | 0 |
| GetState/Keys=1024/MaxAge | 302.1 (295.8–327) | 203.65 (195.8–227.8) | -32.6% | 1 | 0 | 1 | 0 |
| GetState/Keys=1024/MaxAge-8 | 446.8 (426.4–459.9) | 66.1 (61.01–76.47) | -85.2% | 1 | 0 | 1 | 0 |
| GetState/Keys=1024/MaxEntries | 269.3 (264–275.9) | 206.5 (200.6–214.1) | -23.3% | 1 | 0 | 1 | 0 |
| GetState/Keys=1024/MaxEntries-8 | 407.85 (406.3–408.9) | 308.1 (302.8–313.6) | -24.5% | 1 | 0 | 1 | 0 |
| Mixed/Keys=1/Default | 201.45 (199.5–202.3) | 72.07 (70.66–81.96) | -64.2% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1/Default-8 | 294.7 (286.6–332) | 136.8 (118–139.9) | -53.6% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1/GCTime | 493.1 (482–495.3) | 95.295 (92.73–101.9) | -80.7% | 209 | 32 | 5 | 0 |
| Mixed/Keys=1/GCTime-8 | 561.2 (553–575.3) | 153.2 (134.6–174.4) | -72.7% | 209 | 32 | 5 | 0 |
| Mixed/Keys=1/MaxAge | 236.6 (234.5–240.4) | 88.535 (86.74–96.82) | -62.6% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1/MaxAge-8 | 332.7 (322.8–342.8) | 160.25 (152.5–171) | -51.8% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1/MaxEntries | 228.8 (226.1–238) | 120.5 (118.4–125) | -47.3% | 1 | 0 | 1 | 0 |
| Mixed/Keys=1/MaxEntries-8 | 317.2 (310.4–324.7) | 275.05 (269.1–279.8) | -13.3% | 1 | 0 | 1 | 0 |
| Mixed/Keys=1024/Default | 219.05 (213.3–223) | 85.295 (81.43–87.78) | -61.1% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1024/Default-8 | 314.55 (306.6–318.2) | 32.675 (28.81–39.76) | -89.6% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1024/GCTime | 564.25 (557.3–589.2) | 117.6 (111.7–122.9) | -79.2% | 209 | 32 | 5 | 0 |
| Mixed/Keys=1024/GCTime-8 | 624.2 (615.4–635.9) | 42.85 (37.3–52.58) | -93.1% | 209 | 32 | 5 | 0 |
| Mixed/Keys=1024/MaxAge | 248.6 (247.2–265.9) | 105.5 (99.56–109.2) | -57.6% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1024/MaxAge-8 | 357.3 (355.7–361.6) | 39.25 (35.67–42.18) | -89.0% | 1 | 32 | 1 | 0 |
| Mixed/Keys=1024/MaxEntries | 242.85 (242–243.9) | 136.05 (126.4–152) | -44.0% | 1 | 0 | 1 | 0 |
| Mixed/Keys=1024/MaxEntries-8 | 361.25 (352.1–367.7) | 266.4 (241–267.9) | -26.3% | 1 | 0 | 1 | 0 |
| Set/Keys=1/Default | 177.65 (173.3–187.9) | 118.1 (114.1–135.3) | -33.5% | 1 | 64 | 1 | 1 |
| Set/Keys=1/Default-8 | 266.95 (261.6–283) | 227.65 (225.8–234) | -14.7% | 1 | 64 | 1 | 1 |
| Set/Keys=1/GCTime | 492.3 (465.2–509.6) | 155.15 (146.2–166.3) | -68.5% | 209 | 64 | 5 | 1 |
| Set/Keys=1/GCTime-8 | 529.95 (520.7–531.4) | 224.65 (217.6–240.5) | -57.6% | 209 | 64 | 5 | 1 |
| Set/Keys=1/MaxAge | 182.8 (178.8–216.8) | 114.35 (114.2–117.9) | -37.4% | 1 | 64 | 1 | 1 |
| Set/Keys=1/MaxAge-8 | 268.65 (266.4–273.6) | 232.9 (229.5–241.6) | -13.3% | 1 | 64 | 1 | 1 |
| Set/Keys=1/MaxEntries | 206 (198.1–211.7) | 136.45 (134.9–141.6) | -33.8% | 1 | 0 | 1 | 0 |
| Set/Keys=1/MaxEntries-8 | 288.5 (284.4–298.1) | 269.15 (258.1–272.9) | -6.7% | 1 | 0 | 1 | 0 |
| Set/Keys=1024/Default | 192.4 (188.7–194.2) | 133 (129.6–149.5) | -30.9% | 1 | 64 | 1 | 1 |
| Set/Keys=1024/Default-8 | 292.2 (288–294) | 55.735 (51.63–59.99) | -80.9% | 1 | 64 | 1 | 1 |
| Set/Keys=1024/GCTime | 572.25 (557.3–585.8) | 177.2 (170.9–199.1) | -69.0% | 209 | 64 | 5 | 1 |
| Set/Keys=1024/GCTime-8 | 591.35 (582.4–604.2) | 70.89 (65.26–117.7) | -88.0% | 209 | 64 | 5 | 1 |
| Set/Keys=1024/MaxAge | 197.2 (191–216.6) | 133.65 (130.9–141.9) | -32.2% | 1 | 64 | 1 | 1 |
| Set/Keys=1024/MaxAge-8 | 300.85 (293–302.7) | 58.11 (54.19–63.9) | -80.7% | 1 | 64 | 1 | 1 |
| Set/Keys=1024/MaxEntries | 222.9 (218.3–226.7) | 154.35 (152.5–180.7) | -30.8% | 1 | 0 | 1 | 0 |
| Set/Keys=1024/MaxEntries-8 | 335.3 (333.8–342.5) | 272.45 (270–280) | -18.7% | 1 | 0 | 1 | 0 |
