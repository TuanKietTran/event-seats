# Peak load research: event registration and ticket rushes

As of December 2026.

I wanted the load tests for event-seats to reflect what real ticket sales look like, not round numbers I picked by feel. So I went through public reports on big registration and ticket rushes in Vietnam, Southeast Asia, India, Europe, the US and global events, and turned them into four benchmark tiers.

The short version: when a sale is hot, the queue is usually 3 to 90 times larger than the number of seats. The part that actually writes seats to the database stays modest, at tens to hundreds of orders per second. That means the waiting room and the seat database need to be tested as two separate problems.

## Benchmark tiers

| Tier | Based on | Seats on sale | People in queue | Joins at opening | Status checks (polling every 10 s) | Seat holds per second |
| --- | --- | --- | --- | --- | --- | --- |
| T1 Local | Festival sales in Brazil [16] | 2k to 5k | 10k | 400/s | 1k/s | 50 |
| T2 National | Vietnamese concert sales [2][10] | 20k to 50k | 150k | 5k/s | 15k/s | 200 |
| T2b National, free tickets | Tổ quốc trong tim 2026 [3] | about 40k | registration only | 66k requests/s for 90 s | same | 500 claims/s |
| T3 Regional | Taylor Swift in Singapore and France, BTS 2026 [5][13][14] | 300k over 6 shows | 1M | 20k/s for 10 s, then 1.7k/s | 100k/s | 300 |
| T4 Global | Taylor Swift US, Coldplay India, World Cup 2026 [6][9][15] | 2M or more | 3.5M to 13M | 50k/s or more (my estimate) | 350k/s or more (my estimate) | 1k |

My earlier guesses were 100 users for a small event and 10,000 for a big one. The data says those should be closer to 10k and 150k, with a regional peak around 1M. Even the smallest documented spike, about 25k visitors per minute [16], already means roughly 400 new arrivals every second.

## What the data shows

Most figures below are exactly as the source reports them. Where I worked out a rate or a ratio myself, I say so.

**Vietnam.** The biggest documented rush is a free one. When registration opened for the national concert Tổ quốc trong tim in Ho Chi Minh City in August 2026, the system logged 5,729,323 access requests, and every online ticket was claimed within 1 minute 27 seconds [3]. That works out to about 66k requests per second on average. The 2025 edition in Hanoi drew around 3 million requests [3]. For paid shows, about 150,000 people were still waiting 30 minutes after sales opened for Anh trai vượt ngàn chông gai in Hanoi in November 2024. The page went down at opening and tickets were gone in about 50 minutes [10]. BIGBANG's Hanoi shows in 2026 peaked at more than 150,000 people in the queue and sold out in about 90 minutes on general sale [2]. G-Dragon's Hanoi show in October 2025 sold out in 30 minutes [8]. For films, Avengers: Doomsday took about US$384k in Vietnamese advance sales in its first 24 hours, a local record, and US$1.34M by December 16 [1a][1b]. No traffic figures were published for it. At around US$4 a ticket, that is roughly 95k tickets in a day, which is my estimate.

**Southeast Asia and Asia.** More than 1 million queue numbers were handed out within 10 minutes of Taylor Swift's Singapore presale in July 2023 [13]. That is about 1,700 people joining every second. For BTS's 2026 tour presale, one buyer saw more than 141,000 people ahead of them within seconds for a stadium of about 40,000 seats [5]. In India, more than 13 million people joined the BookMyShow queue for Coldplay's Mumbai shows, which had about 150,000 tickets. The site crashed seconds before the sale started [9]. That is about 87 people per ticket, my calculation.

**Europe.** Over a million fans were ahead in the queue for Taylor Swift's French presale in July 2023, and Ticketmaster paused the sale [14]. The Oasis reunion sale in August 2024 was expected to draw more than a million fans. It took around 10 hours instead of minutes, with errors and people being dropped from the queue [12]. Glastonbury 2025 sold out in 35 minutes [11]. The Paris 2024 Olympics sold 3.25 million tickets in their first phase [17].

**United States and global.** Ticketmaster's own account of the Taylor Swift US presale in November 2022 is the most detailed public data. 3.5 million people registered, 1.5 million were invited, and the system handled 3.5 billion requests in one day, four times its previous peak. More than 2 million tickets sold that day, and about 15% of site interactions failed [15]. Spread over 24 hours, that is about 40k requests per second on average, my calculation. Draw-based sales look very different. The World Cup 2026 Visa presale draw had more than 4.5 million entries over 10 days [7a], and its third phase got 5 million ticket requests in the first 24 hours [6]. LA28 Olympic registration passed 5 million at about 100,000 new sign-ups a day [4]. In 2019, Avengers: Endgame presales left US fans in virtual lines of more than an hour and caused errors on cinema sites [18].

**Arrival rates from a queue provider.** One Brazilian festival sale peaked near 25,000 visitors per minute, with 10,000 per minute arriving before the sale even opened. Another peaked at 18,000 per minute. In one concert sale, only 4% of 3.3 million requests came from real visitors [16].

## Case studies

| Event | Region | Sale date | Supply | Reported demand | Result | Source |
| --- | --- | --- | --- | --- | --- | --- |
| Avengers: Doomsday advance tickets | Vietnam | Dec 10, 2026 | Cinemas nationwide | US$384k in 24 h, US$1.34M by Dec 16 | No outage reported | [1a][1b] |
| BIGBANG Hanoi | Vietnam | Aug 2026 | 2 shows | 150k+ in queue at peak | General sale sold out in about 90 min | [2] |
| Tổ quốc trong tim 2026 (free) | Vietnam | Aug 2026 | About 40k attendees | 5,729,323 access requests | Claimed in 1 min 27 s | [3] |
| LA28 Olympics ticket draw | US and global | Feb to Mar 2026 | 12 tickets per fan | 5M+ registrations | Timed purchase slots | [4] |
| BTS Arirang tour presale | Global | Jan 22, 2026 | About 40k seats (one show) | 141k+ ahead in queue within seconds | Sold out | [5] |
| FIFA World Cup 2026, phase 3 | Global | Dec 2025 | 6.5M tickets in total | 5M requests in 24 h | Lottery | [6] |
| FIFA World Cup 2026, Visa presale | Global | Sep to Oct 2025 | First phase | 4.5M entries in 10 days | 1M+ tickets sold | [7a][7b] |
| G-Dragon Hanoi | Vietnam | Oct 9, 2025 | 1 show | Not published | Sold out in 30 min | [8] |
| Coldplay Mumbai | India | Sep 22, 2024 | About 150k tickets | 13M+ in queue | Site crashed at opening | [9] |
| Anh trai vượt ngàn chông gai, Hanoi | Vietnam | Nov 12, 2024 | About 20k (my estimate from the HCMC show) | About 150k waiting after 30 min | Crashed at opening, sold out in about 50 min | [10] |
| Glastonbury 2025 | UK | Nov 17, 2024 | Main tickets | Not published | Sold out in 35 min | [11] |
| Oasis reunion | UK and Ireland | Aug 31, 2024 | 3 ticket sites | 1M+ expected | Took about 10 h | [12] |
| Taylor Swift Singapore | Southeast Asia | Jul 5, 2023 | 6 shows, 300k+ fans | 1M+ queue numbers in 10 min | Presale sold out in about 3 h | [13] |
| Taylor Swift France | Europe | Jul 11, 2023 | 6 shows | 1M+ ahead in queue | Sale paused | [14] |
| Taylor Swift US | US | Nov 15, 2022 | 52 dates, 2.4M tickets | 3.5M registered, 3.5B requests in a day | 2M+ sold in a day, public sale cancelled | [15] |
| Paris 2024 Olympics | Europe | Feb 2023 | 10M tickets in total | Draw-based | 3.25M sold in phase 1 | [17] |
| Avengers: Endgame presale | US, UK, Canada | Apr 2, 2019 | Cinemas | Virtual lines over 1 h | Errors at AMC and Cineplex | [18] |

## Benchmark plan for event-seats

I test the waiting room and the seat database separately first, then together. Every tier has to pass the same bar: no seat is ever sold twice, no waitlist entry is lost, and 99% of seat holds finish in under 300 ms.

| Tier | Waitlist load | Seat load | Pass bar | How to run it |
| --- | --- | --- | --- | --- |
| T1 Local | 10k virtual users join over 25 s and poll every 10 s | 2,000 seats, 50 holds/s, holds expire after 10 min | Sells out with no double booking | k6 on one machine against one app and one Postgres |
| T2 National | 150k join, 5k/s for the first 30 s, 15k status checks/s | 20k seats, 200 holds/s, plus 1k users fighting over the same 100 seats | 20k seats gone in under 10 min (real sales take 30 to 90 min), lock waits stay bounded | k6 spread across 3 to 5 load machines on k8s |
| T2b Free tickets | 66k requests/s for 90 s, one claim per person | 40k claims, 500/s written | Everyone claims once at most, the rest see a clean "sold out" | Spike test on the front door only, hand out tokens up front and write in the background |
| T3 Regional | 1M entries, 20k/s for 10 s then 1.7k/s for 10 min, 100k status checks/s | 300k seats over 6 shows, 300 holds/s | Queue order is kept, status comes from a cache or a push channel, not Postgres | Seed 1M rows directly, drive 50k live users, simulate the rest by insert rate |
| T4 Global | 3.5M to 13M entries, 350k+ status checks/s (my estimate) | 2M seats, 1k holds/s | Split by show, the database never sees raw polling | Model it rather than run it whole: replay T3 per show and add up |

Three things matter more than raw throughput:

1. **Contention.** Many buyers chasing a few good seats. I use `SELECT ... FOR UPDATE SKIP LOCKED` or a version column per seat, and measure how often requests retry.
2. **Admission rate.** The waitlist should only let people through as fast as checkout can handle them. Ticketmaster says a stadium show normally takes about an hour to sell through [15], which is roughly 20 tickets per second.
3. **Bots.** Most raw traffic in a hot sale is not real people [16]. A per-account rate limit and one queue spot per verified person need to be in place before the numbers mean anything.

## Caveats

- **A queue number is not a concurrent user.** It counts tabs, devices and bots, not unique people or open connections. I treat it as an upper bound on waitlist rows.
- **Requests are not people.** Ticketmaster's 3.5 billion requests [15] and the 5.7 million requests for Tổ quốc trong tim [3] include retries and polling. The per-second rates here are averages, so real peaks are higher.
- **Vietnamese platforms publish very little.** None of them has released concurrent-user or requests-per-second figures. The Vietnamese numbers come from news reports of queue size and sell-out time, and the Anh trai seat count is my estimate.
- **Doomsday has no traffic data.** Only advance revenue is public, and the ticket count assumes about US$4 per ticket.
- **Draws spread the load out.** FIFA and the Olympics take registrations over days and then sell in timed slots, so their totals are huge but the per-second load is low. Instant sales like Coldplay, BTS and Taylor Swift are the real stress cases.
- **The tiers are targets, not measurements.** The T4 estimates are extrapolated from Ticketmaster's daily total.

## References

- [1a] VietNamNet, "Avengers: Doomsday sparks 500,000 advance ticket frenzy in Vietnam", Dec 11, 2026. https://vietnamnet.vn/en/avengers-doomsday-sparks-500-000-advance-ticket-frenzy-in-vietnam-2584337.html
- [1b] VietNamNet, "Avengers: Doomsday breaks advance ticket sales records in Vietnam", Dec 16, 2026. https://vietnamnet.vn/en/avengers-doomsday-breaks-advance-ticket-sales-records-in-vietnam-2585886.html
- [2] VietNamNet, "BIGBANG Hanoi ticket rush puts CTicket technology to the test", Aug 21, 2026. https://vietnamnet.vn/en/bigbang-hanoi-ticket-rush-puts-cticket-technology-to-the-test-2547749.html
- [3] Nhân Dân, "Hơn 5,7 triệu lượt yêu cầu, vé chương trình Tổ quốc trong tim 2026 hết chỉ sau 1 phút 27 giây", Aug 8, 2026. https://nhandan.vn/post-980614.html
- [4] LA28, "More than 5 million fans around the world registered for LA28 ticket draw", Feb 23, 2026. https://la28.org/en/newsroom/more-than-5-million-fans-around-the-world-registered-for-la28-ticket-draw.html
- [5] Khaleej Times, "BTS fans battle for presale tickets for Arirang world tour", Jan 23, 2026. https://www.khaleejtimes.com/entertainment/bts-fans-army-battle-for-presale-tickets-arirang-world-tour
- [6] FIFA, "Five million ticket requests in 24 hours underlines global demand for FIFA World Cup 2026", Dec 12, 2025. https://inside.fifa.com/en/news/five-million-ticket-requests-in-24-hours-underlines-global-demand-fifa-world-cup-2026
- [7a] FIFA, "4,5 millions de personnes inscrites au tirage au sort de la première phase de vente", Sep 19, 2025. https://inside.fifa.com/fr/news/4-5-millions-personnes-tirage-au-sort-premiere-phase-vente-billets-coupe-du-monde-fifa-2026
- [7b] Inside World Football, "FIFA says 1 million 2026 tickets sold in first presale draw", Oct 17, 2025. https://www.insideworldfootball.com/2025/10/17/fifa-says-1-million-2026-tickets-sold-first-presale-draw/
- [8] Tuổi Trẻ News, "G-Dragon concert in Hanoi sells out in 30 minutes", Oct 10, 2025. https://news.tuoitre.vn/g-dragon-concert-in-hanoi-sells-out-in-30-minutes-103251010102834308.htm
- [9] Free Press Journal, "BookMyShow crashes as 13 million fans rush for Coldplay Mumbai tickets", Sep 2024. https://www.freepressjournal.in/amp/mumbai/coldplay-india-tour-2025-bookmyshow-crashes-as-13-million-fans-rush-for-tickets-to-mumbai-concerts
- [10] Znews, "Concert Anh trai cháy vé, sập hệ thống", Nov 12, 2024. https://znews.vn/concert-anh-trai-chay-ve-sap-he-thong-post1510543.html
- [11] ITV News, "Glastonbury tickets sell out in less than 40 minutes", Nov 18, 2024. https://www.itv.com/news/westcountry/2024-11-17/glastonbury-tickets-sell-out-in-less-than-40-minutes
- [12] South China Morning Post, "Oasis tickets sell out as tech issues frustrate fans", Sep 1, 2024. https://www.scmp.com/news/world/europe/article/3276723/oasis-tickets-sell-out-tech-issues-frustrate-fans
- [13] The Star, "Over 1 million queue numbers issued within 10 minutes of UOB pre-sale", Jul 5, 2023. https://www.thestar.com.my/lifestyle/entertainment/2023/07/05/taylor-swift-sg-concert-over-1-million-queue-numbers-issued-for-tickets-within-10-minutes-of-uob-pre-sale
- [14] Fortune, "Ticketmaster France crashes with 1 million in the Eras Tour queue", Jul 11, 2023. https://fortune.com/2023/07/11/ticketmaster-france-crashes-taylor-swift-eras-tour-1-million-queue/
- [15] Ticketmaster, "Taylor Swift | The Eras Tour onsale explained", Nov 19, 2022. https://business.ticketmaster.com/press-release/taylor-swift-the-eras-tour-onsale-explained/
- [16] Queue-it, "Online ticket queue" (customer figures for Ingresso, Sympla and others). https://queue-it.com/blog/online-ticket-queue/
- [17] IOC, "Paris 2024 ticketing: phase one figures and what to expect in phase two", 2023. https://www.olympics.com/ioc/news/paris-2024-ticketing-first-phase-figures
- [18] Engadget, "Avengers: Endgame pre-sales are crashing movie ticket sites", Apr 2, 2019. https://www.engadget.com/2019/04/02/avengers-endgame-pre-sales-movie-ticket-sites-crashing-atom-amc-fandango/
