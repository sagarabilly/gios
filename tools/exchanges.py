"""Writes internal/markets/exchanges.json: when each stock exchange trades.

The hours and holidays come from the open-source project exchange_calendars
(Apache License 2.0). To renew them:

    pip install exchange_calendars
    python tools/exchanges.py internal/markets/exchanges.json

What the project leaves out (lunch breaks in Asia, holidays that governments
announce late) and the exchanges it lacks are in BETTER and MORE below, checked
by hand against the exchanges' own notices in December 2026. A time with an "n"
behind it is New York time: some exchanges in Latin America move with it.
"""
import datetime as dt
import json
import sys

import exchange_calendars as xc
import pandas as pd

# code, name, city, country, latitude, longitude
PLACES = """
XNZE|New Zealand Exchange|Wellington|NZL|-41.279|174.780
XASX|Australian Securities Exchange|Sydney|AUS|-33.864|151.209
XTKS|Tokyo Stock Exchange|Tokyo|JPN|35.682|139.778
XKRX|Korea Exchange|Seoul|KOR|37.522|126.928
XPHS|Philippine Stock Exchange|Manila|PHL|14.555|121.048
XSHG|Shanghai and Shenzhen exchanges|Shanghai|CHN|31.236|121.502
XHKG|Hong Kong Exchange|Hong Kong|HKG|22.283|114.158
XTAI|Taiwan Stock Exchange|Taipei|TWN|25.034|121.565
XSES|Singapore Exchange|Singapore|SGP|1.279|103.850
XKLS|Bursa Malaysia|Kuala Lumpur|MYS|3.148|101.693
XIDX|Indonesia Stock Exchange|Jakarta|IDN|-6.224|106.808
XBKK|Stock Exchange of Thailand|Bangkok|THA|13.760|100.567
XBOM|Bombay and National exchanges|Mumbai|IND|18.930|72.834
XKAR|Pakistan Stock Exchange|Karachi|PAK|24.849|67.002
XDFM|Dubai Financial Market|Dubai|ARE|25.223|55.287
XSAU|Saudi Exchange|Riyadh|SAU|24.711|46.674
XMOS|Moscow Exchange|Moscow|RUS|55.756|37.606
XIST|Borsa Istanbul|Istanbul|TUR|41.113|29.020
XTAE|Tel Aviv Stock Exchange|Tel Aviv|ISR|32.064|34.774
XJSE|Johannesburg Stock Exchange|Johannesburg|ZAF|-26.100|28.057
ASEX|Athens Stock Exchange|Athens|GRC|37.984|23.728
XBSE|Bucharest Stock Exchange|Bucharest|ROU|44.426|26.103
XHEL|Nasdaq Helsinki|Helsinki|FIN|60.170|24.941
XWAR|Warsaw Stock Exchange|Warsaw|POL|52.229|21.020
XBUD|Budapest Stock Exchange|Budapest|HUN|47.504|19.050
XPRA|Prague Stock Exchange|Prague|CZE|50.080|14.430
XWBO|Vienna Stock Exchange|Vienna|AUT|48.208|16.373
XSTO|Nasdaq Stockholm|Stockholm|SWE|59.329|18.069
XCSE|Nasdaq Copenhagen|Copenhagen|DNK|55.676|12.568
XOSL|Oslo Stock Exchange|Oslo|NOR|59.914|10.752
XETR|Frankfurt, Xetra|Frankfurt|DEU|50.115|8.678
XSWX|SIX Swiss Exchange|Zurich|CHE|47.372|8.532
XMIL|Italian Exchange|Milan|ITA|45.465|9.183
XAMS|Euronext Amsterdam|Amsterdam|NLD|52.374|4.895
XBRU|Euronext Brussels|Brussels|BEL|50.848|4.350
XPAR|Euronext Paris|Paris|FRA|48.869|2.341
XMAD|Madrid Stock Exchange|Madrid|ESP|40.417|-3.692
XLIS|Euronext Lisbon|Lisbon|PRT|38.716|-9.142
XDUB|Euronext Dublin|Dublin|IRL|53.344|-6.264
XLON|London Stock Exchange|London|GBR|51.515|-0.099
XICE|Nasdaq Iceland|Reykjavik|ISL|64.147|-21.942
BVMF|B3, Brazil's exchange|São Paulo|BRA|-23.546|-46.634
XBUE|Buenos Aires Stock Exchange|Buenos Aires|ARG|-34.603|-58.371
XSGO|Santiago Stock Exchange|Santiago|CHL|-33.442|-70.651
XNYS|New York: NYSE and Nasdaq|New York|USA|40.707|-74.011
XTSE|Toronto Stock Exchange|Toronto|CAN|43.649|-79.382
XBOG|Colombian Stock Exchange|Bogotá|COL|4.653|-74.055
XLIM|Lima Stock Exchange|Lima|PER|-12.047|-77.031
XMEX|Mexican Stock Exchange|Mexico City|MEX|19.428|-99.166
""".strip().splitlines()

FIVE, OFF = 5, ["", ""]

BETTER = {
    # Rule II-A of 2025, and the exchange's holiday notice of 16 September 2026
    "XIDX": {"week": ["09:00-12:00-13:30-15:49"] * 4 + ["09:00-11:30-14:00-15:49"] + OFF, "until": "2027-12-31", "shut": [
        "2026-12-24", "2026-12-25", "2026-12-31", "2027-01-01", "2027-01-05", "2027-02-05", "2027-03-08", "2027-03-09", "2027-03-10", "2027-03-11",
        "2027-03-12", "2027-03-15", "2027-03-25", "2027-03-26", "2027-05-06", "2027-05-17", "2027-05-18", "2027-05-19", "2027-05-20", "2027-06-01",
        "2027-08-17", "2027-12-24", "2027-12-31"]},
    # The State Council's holiday notice of 5 November 2026; weekends stay closed
    "XSHG": {"until": "2027-12-31", "shut": ["2027-01-01", "2027-02-05", "2027-02-08", "2027-02-09", "2027-02-10", "2027-02-11", "2027-02-12",
        "2027-04-05", "2027-05-03", "2027-05-04", "2027-05-05", "2027-06-09", "2027-09-15", "2027-10-01", "2027-10-04", "2027-10-05", "2027-10-06", "2027-10-07"]},
    # Notices of both exchanges of 22 December 2026
    "XBOM": {"until": "2027-12-31", "shut": ["2026-12-25", "2027-01-26", "2027-03-10", "2027-03-22", "2027-03-26", "2027-04-14", "2027-04-15", "2027-04-19",
        "2027-05-17", "2027-06-16", "2027-10-29"]},
    # The exchange's rulebook, and the Ministry of Manpower's list of holidays
    "XSES": {"week": ["09:00-12:00-13:00-17:00"] * FIVE + OFF, "until": "2027-12-31", "shut": ["2026-12-25", "2027-01-01", "2027-02-08", "2027-03-10",
        "2027-03-26", "2027-05-17", "2027-05-20", "2027-08-09", "2027-10-28"],
        "odd": {"2026-12-24": "09:00-12:00", "2026-12-31": "09:00-12:00", "2027-02-05": "09:00-12:00", "2027-12-24": "09:00-12:00", "2027-12-31": "09:00-12:00"}},
    "XKLS": {"week": ["09:00-12:30-14:30-17:00"] * FIVE + OFF},
    "XBKK": {"week": ["10:00-12:30-14:00-16:30"] * FIVE + OFF},
    "XPHS": {"week": ["09:30-12:00-13:00-15:00"] * FIVE + OFF},
    # Friday has prayers between two sessions; the Eid days of 2027 are not announced yet
    "XKAR": {"week": ["09:32-15:30"] * 4 + ["09:17-12:00-14:32-16:30"] + OFF, "until": "2027-03-07"},
    "XDFM": {"shut": ["2026-12-02", "2026-12-03", "2027-01-01"], "until": "2027-03-06"},
    # The main session starts at 9 since 14 September 2026; holidays from the notice of 30 September
    "XMOS": {"week": ["09:00-19:00"] * FIVE + OFF, "until": "2027-12-30", "shut": ["2026-12-31", "2027-01-01", "2027-01-07", "2027-02-23", "2027-03-08", "2027-11-04"],
        "note": "Shorter sessions run in the morning, in the evening and at weekends."},
    # Closes together with New York
    "BVMF": {"week": ["10:00-16:00n"] * FIVE + OFF},
    "XMEX": {"week": ["09:30n-16:00n"] * FIVE + OFF},
    "XBOG": {"tz": "America/Bogota", "week": ["09:30n-16:00n"] * FIVE + OFF},
    "XLIM": {"week": ["09:30n-16:00n"] * FIVE + OFF},
    # Longer since 2 November 2026
    "XBUE": {"week": ["10:30-18:00"] * FIVE + OFF, "shut+": ["2026-12-31"], "odd": {}, "until": "2027-12-23"},
    "XKRX": {"note": "An after-market runs from 16:00 to 20:00."},
    "XNYS": {"note": "Since December 2026 US shares also trade from 21:00 to 20:00 the next day, from Sunday evening to Friday."},
}

# Exchanges that the project does not have. Their holidays are only entered as far as they are announced.
MORE = [
    {"code": "XNSA", "name": "Nigerian Exchange", "city": "Lagos", "iso3": "NGA", "lat": 6.455, "lon": 3.389, "tz": "Africa/Lagos",
     "week": ["09:30-16:00"] * FIVE + OFF, "shut": ["2026-12-25", "2026-12-28", "2027-01-01"], "odd": {}, "until": "2027-03-08"},
    {"code": "XDHA", "name": "Dhaka Stock Exchange", "city": "Dhaka", "iso3": "BGD", "lat": 23.725, "lon": 90.418, "tz": "Asia/Dhaka",
     "week": ["10:00-14:20"] * 4 + ["", "", "10:00-14:20"], "shut": ["2026-12-16", "2026-12-31"], "odd": {}, "until": "2026-12-31"},
    {"code": "ESX", "name": "Ethiopian Securities Exchange", "city": "Addis Ababa", "iso3": "ETH", "lat": 9.015, "lon": 38.765, "tz": "Africa/Addis_Ababa",
     "week": ["09:30-15:00"] * FIVE + OFF, "shut": ["2027-01-07", "2027-01-19", "2027-03-02"], "odd": {}, "until": "2027-03-08"},
]

START, WISH = pd.Timestamp("2026-12-01"), pd.Timestamp("2028-12-31")


def clock(stamp, tz):
    return stamp.tz_convert(tz).strftime("%H:%M")


def build(code):
    end = WISH
    calendar = None
    while calendar is None:
        try:
            calendar = xc.get_calendar(code, start=START, end=end)
        except ValueError:  # holidays that follow the moon are only known so far ahead
            end -= pd.Timedelta(days=1) if end.day > 1 else pd.Timedelta(days=1)
            end = end.replace(day=1) - pd.Timedelta(days=1) if end.day != 31 else end
            if end < START + pd.Timedelta(days=30):
                raise
    tz = str(calendar.tz)
    usual, days = {}, {}
    for day, row in calendar.schedule.iterrows():
        parts = [clock(row["open"], tz)]
        if not pd.isna(row["break_start"]):
            parts += [clock(row["break_start"], tz), clock(row["break_end"], tz)]
        parts += [clock(row["close"], tz)]
        key = "-".join(parts)
        days[day.date()] = key
        usual.setdefault(day.weekday(), {}).setdefault(key, []).append(day.date())
    # The usual hours of each weekday are the ones it has most often of late.
    week = {}
    for weekday, seen in usual.items():
        week[weekday] = max(seen, key=lambda k: len([d for d in seen[k] if d > START.date() + dt.timedelta(days=20)]))
    shut, odd = [], {}
    day = START.date()
    while day <= end.date():
        if day.weekday() in week:
            if day not in days:
                shut.append(day.isoformat())
            elif days[day] != week[day.weekday()]:
                odd[day.isoformat()] = days[day]
        elif day in days:
            odd[day.isoformat()] = days[day]
        day += dt.timedelta(days=1)
    return {"tz": tz, "week": [week.get(i, "") for i in range(7)], "shut": shut, "odd": odd, "until": end.date().isoformat()}


def main(to):
    out = []
    for line in PLACES:
        code, name, city, iso3, lat, lon = line.split("|")
        better = dict(BETTER.get(code, {}))
        more = better.pop("shut+", [])
        entry = {"code": code, "name": name, "city": city, "iso3": iso3, "lat": float(lat), "lon": float(lon)} | build(code) | better
        entry["shut"] = sorted(set(entry["shut"] + more))
        # New hours replace old ones, but a short day stays short.
        entry["odd"] = {d: h for d, h in entry["odd"].items() if h != entry["week"][dt.date.fromisoformat(d).weekday()]}
        out.append(entry)
        print(code, entry["tz"], entry["week"][0], "closed", len(entry["shut"]), "odd", len(entry["odd"]), "until", entry["until"])
    out += MORE
    with open(to, "w", encoding="utf-8", newline="\n") as f:
        f.write("[\n" + ",\n".join(json.dumps(e, ensure_ascii=False, separators=(",", ":")) for e in out) + "\n]\n")


main(sys.argv[1])
