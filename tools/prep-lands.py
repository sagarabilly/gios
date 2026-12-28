# Builds internal/lands/lands.json.gz: how each country is governed, who lives
# there, what they speak and believe, and what the land grows and makes.
#
#   python -I -X utf8 tools/prep-lands.py <unpacked factbook.json folder> [--review]
#
# The source is the CIA's World Factbook, which is in the public domain. The
# agency closed it in February 2026, so these are its last words, and GIOS
# always says so. The files come from https://github.com/factbook/factbook.json
# (CC0). Nothing is interpreted: long texts are cut at a sentence, and lists of
# shares are split into names and percentages only where that is unmistakable.

import gzip, html, json, re, sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
MONTHS = 'January|February|March|April|May|June|July|August|September|October|November|December'

# The Factbook uses the American GEC codes. Where Natural Earth has none or
# another one, the country is named here.
BY_HAND = {
    'gz': 'PSE', 'we': 'PSE', 'kv': 'XKX', 'od': 'SSD', 'rb': 'SRB', 'ri': 'SRB', 'mj': 'MNE', 'uc': 'CUW', 'nn': 'SXM', 'ee': None, 'xx': None,
    'fr': 'FRA', 'no': 'NOR', 'wi': 'ESH', 'tw': 'TWN', 'as': 'AUS', 'at': 'ATC', 'is': 'ISR', 'tt': 'TLS', 'cg': 'COD', 'cf': 'COG',
}


def clean(s):
    s = html.unescape(html.unescape(s or ''))
    s = re.sub(r'<br\s*/?>|</p>', '; ', s)
    s = re.sub(r'<[^>]+>', '', s).replace('\u00a0', ' ')
    s = re.sub(r'\s+', ' ', s)
    s = re.sub(r'(\s*;\s*)+', '; ', s)
    s = re.sub(r'([:.])\s*;', r'\1', s)
    return s.strip(' ;')


def text(node, *path):
    for k in path:
        node = node.get(k) if isinstance(node, dict) else None
    if isinstance(node, dict):
        node = node.get('text')
    return clean(node) if isinstance(node, str) else ''


def cut(s, n):
    """The beginning of a text, ending where a thought ends."""
    if len(s) <= n:
        return s
    head = s[:n]
    at = max(head.rfind('; '), head.rfind('. '))
    if at > n * 0.4:
        return head[:at].rstrip(' ;.') + '…'
    return head[:head.rfind(' ')].rstrip(' ,;') + '…'


def split(s):
    """Commas and semicolons outside brackets."""
    out, depth, one = [], 0, ''
    for c in s:
        depth += (c == '(') - (c == ')')
        if c in ',;' and depth <= 0:
            out.append(one)
            one = ''
        else:
            one += c
    parts = []
    for x in (x.strip() for x in out + [one]):
        # "ancestral, tribal, animist, or other traditional religions 5.4%" is one group.
        if x.startswith('or ') and '%' in x:
            while parts and '%' not in parts[-1]:
                x = parts.pop() + ', ' + x
        if x:
            parts.append(x)
    return parts


YEAR = re.compile(r'\((?:[^()]*?\b)?((?:19|20)\d\d)(?:[-/]\d+)?(?: est\.?)?\)\s*$')
SHARE = re.compile(r'^(?:and )?(.+?)\s+(?:(less than|<)\s*)?(\d+(?:\.\d+)?)(?:\s*-\s*(\d+(?:\.\d+)?))?%\s*(\(.*\))?$')


def shares(s):
    """[[name, percent], ...] and the year, or nothing if the text is not a plain list of shares."""
    s = re.split(r'; note\b|\bnote:|; ', s)[0].strip()
    y = YEAR.search(s)
    year = int(y.group(1)) if y else 0
    s = YEAR.sub('', s).strip()
    rows, words = [], 0
    for part in split(s):
        m = SHARE.match(part)
        if not m or '%' in m.group(1) or len(m.group(1)) > 70:
            words += 1
            continue
        a, b = float(m.group(3)), m.group(4)
        v = (a + float(b)) / 2 if b else a
        name = m.group(1).strip() + (' ' + m.group(5) if m.group(5) and len(m.group(5)) < 40 else '')
        rows.append([name, round(v, 2)])
    total = sum(v for _, v in rows)
    # Lists that add up to more than everybody count people twice, such as
    # speakers of second languages. Those are kept, because they say so.
    if len(rows) < 2 and not (rows and rows[0][1] >= 50) or total < 40 or total > 330 or words > len(rows):
        return None, year
    return rows, year


def land(d):
    g, p, e, geo = (d.get(k) or {} for k in ('Government', 'People and Society', 'Economy', 'Geography'))
    out = {}

    def put(k, v):
        if v and v.lower() not in ('none', 'na', 'n/a'):
            out[k] = v

    put('formal', text(g, 'Country name', 'conventional long form'))
    put('own', text(g, 'Country name', 'local long form') or text(g, 'Country name', 'local short form'))
    put('form', cut(text(g, 'Government type'), 140))
    put('capital', text(g, 'Capital', 'name'))
    put('law', cut(text(g, 'Legal system'), 180))
    put('votes', cut(text(g, 'Suffrage'), 130))
    put('since', cut(text(g, 'Independence'), 150))
    put('constitution', cut(text(g, 'Constitution', 'history'), 200))
    x = g.get('Executive branch') or {}
    put('state', cut(text(x, 'chief of state'), 170))
    put('gov', cut(text(x, 'head of government'), 170))
    put('chosen', cut(text(x, 'election/appointment process'), 330))
    put('nextHead', cut(text(x, 'expected date of next election'), 110))
    parties = text(g, 'Political parties')
    put('parties', cut(parties, 420))
    houses = []
    for k in ('Legislative branch - lower chamber', 'Legislative branch - upper chamber', 'Legislative branch'):
        h = g.get(k) or {}
        seats = text(h, 'number of seats')
        if k == 'Legislative branch' and houses or not seats:
            continue
        house = {'name': text(h, 'chamber name') or text(h, 'legislature name') or 'Parliament', 'seats': seats}
        for a, b in (('how', 'electoral system'), ('term', 'term in office'), ('last', 'most recent election date'), ('next', 'expected date of next election')):
            if v := text(h, b):
                house[a] = cut(v, 90)
        by = []
        for part in split(text(h, 'parties elected and seats per party')):
            if m := re.match(r'^(.+?)\s*\(?(\d[\d,]*)\)?$', part):
                by.append([m.group(1).strip(), int(m.group(2).replace(',', ''))])
        if len(by) > 1:
            house['by'] = by[:12]
        houses.append(house)
    if houses:
        out['houses'] = houses

    for key, field in (('peoples', 'Ethnic groups'), ('tongues', 'Languages'), ('faiths', 'Religions')):
        whole = text(p, field) or text(p, field, 'Languages')
        if not whole:
            continue
        rows, year = shares(whole)
        one = {'text': cut(whole, 420)}
        if rows:
            one['of'] = rows[:16]
        if not year and (y := YEAR.search(whole)):
            year = int(y.group(1))
        if year:
            one['year'] = year
        note = clean((p.get(field) or {}).get('note') if isinstance((p.get(field) or {}).get('note'), str) else '') or text(p, field, 'note')
        if note:
            one['note'] = cut(re.sub(r'^note( \d)?:\s*', '', note), 260)
        out[key] = one

    put('demonym', text(p, 'Nationality', 'noun'))
    put('holiday', cut(text(g, 'National holiday'), 110))
    put('symbols', cut(text(g, 'National symbol(s)'), 90))
    put('colours', cut(text(g, 'National color(s)') or text(g, 'National colors'), 60))
    put('anthem', cut(text(g, 'National anthem(s)', 'title'), 90))
    put('story', cut(text(d.get('Introduction') or {}, 'Background'), 620))
    put('crops', cut(text(e, 'Agricultural products'), 240))
    put('industry', cut(text(e, 'Industries'), 320))
    put('resources', cut(text(geo, 'Natural resources'), 240))
    put('sells', cut(text(e, 'Exports - commodities'), 220))
    put('sellsTo', cut(text(e, 'Exports - partners'), 160))
    put('buys', cut(text(e, 'Imports - commodities'), 220))
    put('buysFrom', cut(text(e, 'Imports - partners'), 160))
    return out


def main():
    src = Path(sys.argv[1])
    lands = json.loads(gzip.decompress((ROOT / 'internal/geo/data/countries.json.gz').read_bytes()))
    lands = lands if isinstance(lands, list) else lands['countries']
    # Every code is checked by the name it leads to; see "names that differ" in the review.
    fips = {c['fips'].lower(): c['iso3'] for c in lands if c.get('fips') and c['fips'] != '-99'}
    names = {c['iso3']: c['name'] for c in lands}
    out, lost, newest, differ = {}, [], '', []
    for f in sorted(src.glob('*/*.json')):
        if f.parent.name in ('meta', 'oceans', 'world'):
            continue
        d = json.loads(f.read_text('utf8'))
        iso = BY_HAND.get(f.stem, fips.get(f.stem))
        if iso not in names:
            lost.append(f"{f.stem} {text(d.get('Government') or {}, 'Country name', 'conventional short form')}")
            continue
        for y, m in re.findall(r'since \d+ (' + MONTHS + r') (20\d\d)', json.dumps((d.get('Government') or {}).get('Executive branch') or {})):
            newest = max(newest, f'{m}-{MONTHS.split("|").index(y) + 1:02}')
        called = text(d.get('Government') or {}, 'Country name', 'conventional short form')
        if called.split(' ')[0].lower() not in names[iso].lower():
            differ.append(f'{f.stem} {called} = {names[iso]}')
        one = land(d)
        # Gaza and the West Bank are two entries of one country here: the first fills, the second adds what is missing.
        out[iso] = {**one, **out.get(iso, {})}
    body = json.dumps(out, ensure_ascii=False, separators=(',', ':'), sort_keys=True).encode()
    to = ROOT / 'internal/lands/lands.json.gz'
    to.parent.mkdir(exist_ok=True)
    to.write_bytes(gzip.compress(body, 9, mtime=0))
    print(f'{len(out)} countries, {len(body) // 1024} KB, {to.stat().st_size // 1024} KB packed; newest office in it began {newest}')
    print('not on the map:', '; '.join(lost))
    print('no entry:', ', '.join(n for i, n in names.items() if i not in out))
    for k in ('form', 'peoples', 'tongues', 'faiths', 'houses', 'crops', 'industry', 'sells'):
        print(k, sum(k in v for v in out.values()), 'split', sum(isinstance(v.get(k), dict) and 'of' in v[k] for v in out.values()))
    if '--review' in sys.argv:
        print('names that differ:', '; '.join(differ))
        for iso in ('IDN', 'IND', 'NGA', 'BRA', 'ZAF', 'FRA', 'LBN', 'PSE', 'CHN'):
            v = out[iso]
            print('==', iso, v.get('form'), '|', v.get('capital'))
            for k in ('peoples', 'tongues', 'faiths'):
                print('  ', k, v.get(k, {}).get('year'), v.get(k, {}).get('of') or 'TEXT ' + v.get(k, {}).get('text', '')[:200])
            print('  ', json.dumps(v.get('houses'), ensure_ascii=False)[:300])
        over = [(i, k, round(sum(x for _, x in v[k]['of']))) for i, v in out.items() for k in ('peoples', 'tongues', 'faiths') if 'of' in v.get(k, {}) and not 88 < sum(x for _, x in v[k]['of']) < 104]
        print('sums far from 100:', over)
        print('unsplit though they have %:', [(i, k, v[k]['text'][:110]) for i, v in out.items() for k in ('peoples', 'faiths') if k in v and 'of' not in v[k] and v[k]['text'].count('%') > 2][:14])


main()
