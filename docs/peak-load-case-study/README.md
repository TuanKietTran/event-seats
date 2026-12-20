# Peak load case study: event registration and ticket rushes

As of Dec 19, 2026.

## Benchmark tiers

Real rushes put **3x to 90x more people in the queue than there are seats**, but the seat-commit path stays at tens to hundreds of orders/s. So each tier has two loads: the edge (queue joins, status polls) and the seat DB (holds, orders).

| Tier | Real anchor | Seats on sale | Concurrent in queue | Join burst at T0 | Status reads (poll 10 s) | Seat holds/s target |
| --- | --- | --- | --- | --- | --- | --- |
| T1 Local | Brazil festival sales via queue vendor | 2k–5k | 10k | 400/s | 1k req/s | 50 |
| T2 National (VN) | Anh trai, BIGBANG Hanoi | 20k–50k | 150k | 5k/s | 15k req/s | 200 |
| T2b National free claim | Tổ quốc trong tim 2026 | \~40k | n/a (registration) | 66k req/s for 90 s | same | 500 claims/s |
| T3 Regional | Eras Singapore, BTS 2026, Eras France | 300k (6 shows) | 1M | 20k/s first 10 s, then 1.7k/s | 100k req/s | 300 |
| T4 Global | Eras US, Coldplay India, World Cup 2026 | 2M+ | 3.5M–13M | 50k/s+ (est.) | 350k+ req/s (est.) | 1k |

Your placeholders map as: 100 → **10k** (T1), 10,000 → **150k** (T2), regional peak → **1M** (T3). Numbers marked est. are derived, not published.

Versus the old guess: “100 concurrent” is below any real hot sale; the smallest documented burst (about 25k visitors/min) already means 400 arrivals/s.

## Case studies

Seventeen documented rushes, 2019–2026, mostly newest first. Every figure is as the source states it; derived rates are marked est.

| Event | Region | Sale date | Supply | Documented demand | Sell-out / outcome | Source |
| --- | --- | --- | --- | --- | --- | --- |
| Avengers: Doomsday advance tickets | Vietnam | Dec 10, 2026 | Cinema chains nationwide | US$384k in first 24 h (record); US$1.34M by Dec 16. No traffic figure published. \~95k tickets in 24 h at \~US$4/ticket (est.) | No outage reported | [VietNamNet Dec 11](https://vietnamnet.vn/en/avengers-doomsday-sparks-500-000-advance-ticket-frenzy-in-vietnam-2584337.html), [VietNamNet Dec 16](https://vietnamnet.vn/en/avengers-doomsday-breaks-advance-ticket-sales-records-in-vietnam-2585886.html) |
| BIGBANG Hanoi (CTicket) | Vietnam | Aug 2026 | 2 shows | 150k+ buyers queued at peak | General sale gone in \~90 min; presales 2–4 h. Quiz-style bot check, geo/VPN filter | [VietNamNet](https://vietnamnet.vn/en/bigbang-hanoi-ticket-rush-puts-cticket-technology-to-the-test-2547749.html) |
| Tổ quốc trong tim 2026 (free) | Vietnam, HCMC | Aug 2026 | \~40k attendees | 5,729,323 access requests; 2025 Hanoi edition \~3M | All online tickets claimed in 1 min 27 s; \~66k req/s avg (est.) | [Nhân Dân](https://nhandan.vn/post-980614.html), [Tiền Phong](https://tienphong.vn/hon-5-trieu-nguoi-dang-ky-ve-concert-quoc-gia-het-trong-chua-day-hai-phut-post1868753.tpo) |
| LA28 Olympics ticket draw | US / global | Feb–Mar 2026 | Drop 1, 12 per fan | 5M+ registrations, \~100k/day, 194 countries | Timed purchase slots | [LA28](https://la28.org/en/newsroom/more-than-5-million-fans-around-the-world-registered-for-la28-ticket-draw.html) |
| BTS Arirang tour presale | Global | Jan 22, 2026 | \~40k-seat stadium (one show) | 141k+ ahead in queue within seconds; Weverse crashed at tour announcement | Sold out; reporter waited 1.5 h, no ticket | [Khaleej Times](https://www.khaleejtimes.com/entertainment/bts-fans-army-battle-for-presale-tickets-arirang-world-tour) |
| FIFA World Cup 2026, phase 3 draw | Global | Dec 2025 | 6.5M tickets total | 5M ticket requests in first 24 h, 200+ countries | Lottery, so no instant sell-out | [FIFA](https://inside.fifa.com/en/news/five-million-ticket-requests-in-24-hours-underlines-global-demand-fifa-world-cup-2026) |
| FIFA World Cup 2026, Visa presale draw | Global | Sep–Oct 2025 | First phase | 4.5M entries in 10 days, 216 countries | 1M+ tickets sold in phase 1 | [FIFA](https://inside.fifa.com/fr/news/4-5-millions-personnes-tirage-au-sort-premiere-phase-vente-billets-coupe-du-monde-fifa-2026), [Inside World Football](https://www.insideworldfootball.com/2025/10/17/fifa-says-1-million-2026-tickets-sold-first-presale-draw/) |
| G-Dragon Hanoi | Vietnam | Oct 9, 2025 | 1 show, Ocean City | Queue not published | VIP gone in \~20 min, all in 30 min | [Tuổi Trẻ](https://news.tuoitre.vn/g-dragon-concert-in-hanoi-sells-out-in-30-minutes-103251010102834308.htm) |
| Coldplay Mumbai (BookMyShow) | India | Sep 22, 2024 | \~150k tickets, 4 per buyer | 13M+ in online queue | Site crashed seconds before noon; 87 people in queue per ticket (est.) | [Free Press Journal](https://www.freepressjournal.in/amp/mumbai/coldplay-india-tour-2025-bookmyshow-crashes-as-13-million-fans-rush-for-tickets-to-mumbai-concerts) |
| Anh trai vượt ngàn chông gai, Hanoi | Vietnam | Nov 12, 2024 | \~20k (est., based on HCMC show) | \~150k waiting 30 min after open | Page crashed at open; sold out in \~50 min | [Znews](https://znews.vn/concert-anh-trai-chay-ve-sap-he-thong-post1510543.html) |
| Glastonbury 2025 | UK | Nov 17, 2024 | Main tickets, fixed price | Queue not published | Gone in 35 min | [ITV](https://www.itv.com/news/westcountry/2024-11-17/glastonbury-tickets-sell-out-in-less-than-40-minutes) |
| Oasis reunion 2025 | UK / Ireland | Aug 31, 2024 | 3 ticket sites | Expected demand 1M+ | Took \~10 h, not minutes; errors and kick-outs | [SCMP](https://www.scmp.com/news/world/europe/article/3276723/oasis-tickets-sell-out-tech-issues-frustrate-fans) |
| Taylor Swift Singapore | SEA | Jul 5, 2023 | 6 shows, 300k+ fans | 1M+ queue numbers issued in 10 min (\~1.7k joins/s est.) | Presale sold out in \~3 h | [The Star](https://www.thestar.com.my/lifestyle/entertainment/2023/07/05/taylor-swift-sg-concert-over-1-million-queue-numbers-issued-for-tickets-within-10-minutes-of-uob-pre-sale) |
| Taylor Swift France | EU | Jul 11, 2023 | 6 shows | 1M+ ahead in queue | Ticketmaster paused the sale | [Fortune](https://fortune.com/2023/07/11/ticketmaster-france-crashes-taylor-swift-eras-tour-1-million-queue/) |
| Taylor Swift US (Ticketmaster) | US | Nov 15, 2022 | 52 dates, 2.4M sold | 3.5M registered; 1.5M invited; 3.5B system requests in a day (4x prior peak, \~40k req/s daily mean est.) | 2M+ sold in one day; \~15% of interactions failed; public sale cancelled | [Ticketmaster](https://business.ticketmaster.com/press-release/taylor-swift-the-eras-tour-onsale-explained/) |
| Paris 2024 Olympics | EU | Feb 2023 | 10M total, 30 per person | Draw-based | 3.25M sold in phase 1 | [IOC](https://www.olympics.com/ioc/news/paris-2024-ticketing-first-phase-figures) |
| Avengers: Endgame presale | US / UK / CA | Apr 2, 2019 | Cinema chains | Virtual lines over 1 h; Atom sold 3x Infinity War in first hour | AMC and Cineplex errors | [Engadget](https://www.engadget.com/2019/04/02/avengers-endgame-pre-sales-movie-ticket-sites-crashing-atom-amc-fandango/) |

Arrival-rate anchors from a queue vendor: one Brazilian festival sale peaked near 25k visitors/min (\~420/s) with 10k/min arriving before the sale opened; another peaked at 18k/min. In one concert onsale only 4% of 3.3M requests came from real visitors. [Queue-it](https://queue-it.com/blog/online-ticket-queue/)

## Benchmark plan for event-seats

Test the edge and the seat DB separately, then together. The pass bar for every tier: **zero oversold seats, zero lost waitlist entries, p99 hold latency under 300 ms**.

| Tier | Waitlist load | Seat load | Pass bar | How to run |
| --- | --- | --- | --- | --- |
| T1 Local | 10k virtual users join over 25 s (400/s), poll every 10 s | 2,000 seats, 50 holds/s, 10-min hold expiry | Sold out with no oversell; p99 < 300 ms | k6 on one machine against one Go + Postgres pod |
| T2 National | 150k join; 5k/s for the first 30 s; 15k status req/s | 20k seats; 200 holds/s; hot-section test: 1k users on the same 100 seats | 20k seats gone in < 10 min (real: 30–90 min); lock waits stay bounded | Distributed k6 (k6 operator on k8s), 3–5 load nodes |
| T2b Free claim | 66k req/s for 90 s, one claim per ID | 40k claims, 500/s committed | Every ID claims once; excess gets a clean “sold out” | Edge-only spike test; pre-issue tokens, commit async |
| T3 Regional | 1M entries: 20k/s for 10 s, then 1.7k/s for 10 min; 100k status req/s | 300k seats over 6 shows; 300 holds/s | Waitlist order preserved; status served from cache or SSE, not Postgres | Seed 1M rows directly, drive 50k live VUs, fake the rest by insert rate |
| T4 Global | 3.5M–13M entries; 350k+ status req/s (est.) | 2M seats; 1k holds/s | Shard by show; DB never sees raw polling | Model, don’t fully run: replay T3 per shard and sum |

Three checks matter more than raw throughput:

1. **Contention**: many buyers on few seats. Use SELECT … FOR UPDATE SKIP LOCKED or a per-seat version column; measure retries.
2. **Admission rate**: the waitlist lets people in at the rate checkout can absorb (real stadium shows take \~1 h to sell through, about 20 tickets/s).
3. **Bots**: expect most raw requests to be junk (4% real in one onsale). Add a per-account rate limit and one queue slot per verified ID before load testing.

## Caveats

- **Queue size is not concurrency.** Queue numbers count tabs, devices and bots, not unique people or open connections. Treat them as an upper bound on waitlist rows.
- **Requests are not people.** 3.5B requests (Eras US) and 5.7M access requests (Tổ quốc trong tim) include retries and polls. Per-second rates here are averages; real peaks run higher.
- **Vietnam publishes little.** No VN platform has released concurrent-user or requests/s figures. VN numbers come from news reports of queue size and sell-out time. The Anh trai seat count is estimated from the HCMC show.
- **Doomsday has no traffic data.** Only advance revenue is public. The ticket count assumes about US$4 per ticket.
- **Draws flatten peaks.** FIFA and the Olympics register over days, then sell in timed slots, so their totals are huge but per-second load is low. Instant on-sales (Coldplay, BTS, Eras) are the real stress cases.
- **Derived tiers are targets, not measurements.** The est. values in the T4 row extrapolate from Ticketmaster’s daily total.
