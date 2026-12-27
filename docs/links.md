# How links are found without false claims

GIOS can measure timing, distance and rarity. It cannot see causes, so it never says that it does.

![How each question was tested](links.webp)

1. **One event, one entry.** Reports of the same earthquake or storm from several agencies are merged first, so an event cannot confirm itself.
2. **Questions are fixed in advance.** There are 11, such as "tropical cyclone, then flooding along its track". Each has a documented mechanism, a published reference and a fixed time window. Choosing them after seeing the data is how false patterns are made.
3. **History is tested against luck.** One record is slid along the other through every possible shift. That keeps clusters and hot spots intact and breaks only the timing. The test is also run backwards in time. It needs at least 8 finished cases and enough shared history, or GIOS says that it cannot tell yet.
4. **Every recent pair is tested against its own place.** A flood in the rainy season is not a surprise. Because hundreds of pairs are tested at once, the limit is set so that at most about one in ten of the links shown should be a coincidence.
5. **The engine tests itself.** Six control questions have no known mechanism, such as "geomagnetic storm, then a large earthquake". GIOS also asks its questions about thousands of random dates. If the controls fire too often, or random dates look special, it marks itself as degraded and demands ten times stronger evidence.
6. **Both sides are shown.** Each link lists what speaks for it, what speaks against it and any third event that could explain both. Pairs that failed the test can be read too.
7. **The wording is checked by the program.** A sentence of its own that claims a cause does not get through.

Links come in four grades:

| Grade | Meaning |
|---|---|
| Stated by an authority | The responsible agency itself links the two, such as a tsunami bulletin that names its earthquake |
| Fits a known process | Order, place and timing match a documented process, more often than chance would |
| In sequence only | One came after the other, such as aftershocks. That alone means nothing |
| Same story in the news | A headline appears to be about this event |

Prices, flights, ships and power are shown beside the events, but the engine does not look at them. They react to everything and change every minute, so a search among them would always find something, and almost none of it would mean anything.

The code is in [`internal/correlate`](../internal/correlate): the questions in `mechanisms.go`, the statistics in `stats.go`, the rules for wording in `language.go`.

## The daily report

GIOS writes a first report about three minutes after launch and closes each day just after midnight UTC. If the computer was asleep then, it writes one soon after waking. Plain rules collect the facts, and every sentence can be traced to its source.

If the optional AI writer is installed, it only rewords those facts, and GIOS checks each sentence it returns: every number, unit, place and comparison must be in the facts, and no cause may be added. A sentence that fails is replaced by the plain fact. The page shows how many were kept and refused.
