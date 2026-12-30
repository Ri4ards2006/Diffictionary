#!/usr/bin/env python3
"""Build the embedded lexicon (internal/lexicon/data/*.tsv.gz).

Inputs (see internal/lexicon/data/SOURCES.md):
  --ding      Ding word list "de-en" (Ubuntu package trans-de-en)
  --wordnet   WordNet 3.0 dict directory (Ubuntu package wordnet-base)
  --wordfreq  wordfreq/data directory from the wordfreq wheel (PyPI)

Output line: key <TAB> banality 0-100 <TAB> translation; translation; ...
Needs `pip install msgpack`. Everything else is stdlib.
"""
import argparse
import collections
import gzip
import math
import re
from pathlib import Path

import msgpack

MAX_TRANSLATIONS = 5
MAX_WORDS_PER_PHRASE = 3

# How tangible the WordNet lexicographer categories are (0 = pure idea, 1 = you can kick it).
LEX = {
    "noun.Tops": .5, "noun.act": .35, "noun.animal": 1, "noun.artifact": 1, "noun.attribute": .15,
    "noun.body": 1, "noun.cognition": 0, "noun.communication": .3, "noun.event": .5, "noun.feeling": .15,
    "noun.food": 1, "noun.group": .5, "noun.location": .7, "noun.motive": 0, "noun.object": 1,
    "noun.person": .9, "noun.phenomenon": .7, "noun.plant": 1, "noun.possession": .5, "noun.process": .3,
    "noun.quantity": .4, "noun.relation": .1, "noun.shape": .7, "noun.state": .2, "noun.substance": 1,
    "noun.time": .5, "verb.body": .8, "verb.change": .5, "verb.cognition": .1, "verb.communication": .4,
    "verb.competition": .5, "verb.consumption": .9, "verb.contact": .8, "verb.creation": .6,
    "verb.emotion": .2, "verb.motion": .8, "verb.perception": .6, "verb.possession": .5,
    "verb.social": .3, "verb.stative": .3, "verb.weather": .9,
    "adj.all": .4, "adj.pert": .2, "adj.ppl": .4, "adv.all": .4,
}
# Index = lex_filenum in the WordNet data files.
LEXNAMES = ("adj.all adj.pert adv.all noun.Tops noun.act noun.animal noun.artifact noun.attribute noun.body "
            "noun.cognition noun.communication noun.event noun.feeling noun.food noun.group noun.location "
            "noun.motive noun.object noun.person noun.phenomenon noun.plant noun.possession noun.process "
            "noun.quantity noun.relation noun.shape noun.state noun.substance noun.time verb.body verb.change "
            "verb.cognition verb.communication verb.competition verb.consumption verb.contact verb.creation "
            "verb.emotion verb.motion verb.perception verb.possession verb.social verb.stative verb.weather "
            "adj.ppl").split()
SUFFIXES = {
    "noun": [("s", ""), ("ses", "s"), ("xes", "x"), ("zes", "z"), ("ches", "ch"), ("shes", "sh"),
             ("men", "man"), ("ies", "y")],
    "verb": [("s", ""), ("ies", "y"), ("es", "e"), ("es", ""), ("ed", "e"), ("ed", ""), ("ing", "e"), ("ing", "")],
    "adj": [("er", ""), ("est", ""), ("er", "e"), ("est", "e")],
}


def load_zipf(path):
    """wordfreq cBpack: list index = -centibels, so zipf = 9 - index/100."""
    bins = msgpack.load(gzip.open(path), raw=False)
    return {w: 9 - i / 100 for i, words in enumerate(bins[1:]) for w in words}


class WordNet:
    def __init__(self, root):
        self.senses = collections.defaultdict(dict)  # word -> {lexname: weight}
        self.lemmas = collections.defaultdict(set)   # pos -> words
        self.exceptions = {}
        for line in open(root / "cntlist.rev", encoding="latin-1"):
            key, _, count = line.split()
            word, rest = key.split("%")
            lex = LEXNAMES[int(rest.split(":")[1])]
            word = word.replace("_", " ")
            self.senses[word][lex] = self.senses[word].get(lex, 0) + int(count)
        for pos in ("noun", "verb", "adj"):
            lex_of = {}
            for line in open(root / f"data.{pos}", encoding="latin-1"):
                if not line.startswith(" "):
                    offset, lexnum = line.split(" ", 2)[:2]
                    lex_of[offset] = LEXNAMES[int(lexnum)]
            for line in open(root / f"index.{pos}", encoding="latin-1"):
                if line.startswith(" "):
                    continue
                parts = line.split()
                word, n = parts[0].replace("_", " "), int(parts[2])
                self.lemmas[pos].add(word)
                for rank, offset in enumerate(parts[-n:]):  # untagged senses: small rank-based prior
                    lex = lex_of[offset]
                    self.senses[word][lex] = self.senses[word].get(lex, 0) + 1 / (1 + rank)
            for line in open(root / f"{pos}.exc", encoding="latin-1"):
                form, *bases = line.split()
                self.exceptions.setdefault(form.replace("_", " "), set()).update(b.replace("_", " ") for b in bases)

    def bases(self, word):
        out = set(self.exceptions.get(word, ()))
        for pos, rules in SUFFIXES.items():
            for old, new in rules:
                if word.endswith(old) and len(word) > len(old) + 1:
                    base = word[: -len(old)] + new
                    if base in self.lemmas[pos]:
                        out.add(base)
        return out - {word}

    def concreteness(self, word):
        """Usage-weighted mean over senses; None if WordNet does not know the word."""
        found = self.senses.get(word)
        if not found:
            return max((self.concreteness(b) for b in self.bases(word) if b in self.senses), default=None)
        total = sum(found.values())
        return sum(LEX[lex] * n for lex, n in found.items()) / total


def banality(zipf, concreteness):
    freq = min(1, max(0, (zipf - 2.0) / 3.0))
    c = .4 if concreteness is None else concreteness
    return round(100 * (.7 * freq + .3 * c))


NOISE = re.compile(r"\{[^}]*\}|\[[^\]]*\]|\([^)]*\)|<[^>]*>")
WORD = re.compile(r"[A-Za-zÄÖÜäöüßéèêàâçñ]+(?:[-'’][A-Za-zÄÖÜäöüßéèêàâçñ]+)*")
PLACEHOLDER = re.compile(r"\b(etw|jdm|jdn|jds|jd|sb|sth|usw|etc)\b\.?")
# "etw. übersetzen" and "to translate sth." are plain verbs; placeholders elsewhere
# ("auf etw. achten") are not, so those terms are dropped.
DE_OBJECT = re.compile(r"^((etw|jdm|jdn|jd)\.[/ ]*)+")
EN_OBJECT = re.compile(r"( (sb|sth)\.(/(sb|sth)\.)?)+$")


def clean(term, english):
    term = " ".join(NOISE.sub(" ", term).split()).replace("’", "'")
    term = (EN_OBJECT if english else DE_OBJECT).sub("", term).rstrip("!?. ")
    if PLACEHOLDER.search(term):
        return None
    if english and term.startswith("to ") and len(term) > 4:
        term = term[3:]
    words = term.split(" ")
    if not term or len(words) > MAX_WORDS_PER_PHRASE or not all(WORD.fullmatch(w) for w in words):
        return None
    return term


def split_terms(segment, english):
    # Semicolons inside brackets do not separate terms.
    masked = NOISE.sub(lambda m: m.group().replace(";", ","), segment)
    return [c for t in masked.split(";") if (c := clean(t, english))]


def zipf_of(term, table):
    """A phrase is as rare as its rarest word, minus a bit per extra word."""
    words = term.lower().split(" ")
    return min(table.get(w, 0) for w in words) - .5 * (len(words) - 1)


def umlaut_free(w):
    return w.lower().translate(str.maketrans("äöü", "aou"))


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--ding", type=Path, required=True)
    ap.add_argument("--wordnet", type=Path, required=True)
    ap.add_argument("--wordfreq", type=Path, required=True)
    ap.add_argument("--out", type=Path, default=Path(__file__).parent.parent / "internal/lexicon/data")
    ap.add_argument("--show", nargs="*", default=[], help="print these words instead of writing files")
    args = ap.parse_args()

    zipf = {"en": load_zipf(args.wordfreq / "large_en.msgpack.gz"),
            "de": load_zipf(args.wordfreq / "large_de.msgpack.gz")}
    wn = WordNet(args.wordnet)

    pairs = {"en": collections.defaultdict(collections.Counter), "de": collections.defaultdict(collections.Counter)}
    de_base = collections.defaultdict(set)
    for line in open(args.ding, encoding="utf-8"):
        if line.startswith("#") or " :: " not in line:
            continue
        left, right = line.rstrip("\n").split(" :: ", 1)
        left, right = left.split(" | "), right.split(" | ")
        if len(left) != len(right):
            left, right = left[:1], right[:1]
        head = split_terms(left[0], False)
        for i, (de_seg, en_seg) in enumerate(zip(left, right)):
            de_terms, en_terms = split_terms(de_seg, False), split_terms(en_seg, True)
            for a, de in enumerate(de_terms):
                for b, en in enumerate(en_terms):
                    weight = 1 / ((1 + a) * (1 + b)) * (1 if i == 0 else .4)
                    pairs["en"][en.lower()][de] += weight * (1 + max(0, zipf_of(de, zipf["de"])))
                    pairs["de"][de.lower()][en] += weight * (1 + max(0, zipf_of(en, zipf["en"])))
                if i and " " not in de:  # Häuser -> Haus, so plurals are not a loophole
                    for h in head:
                        n = max(3, math.ceil(len(h) * .7))
                        if " " not in h and umlaut_free(h)[:n] == umlaut_free(de)[:n]:
                            de_base[de.lower()].add(h.lower())

    def score_en(word):
        def own(w):
            c = wn.concreteness(w)
            if c is None and " " in w:
                c = wn.concreteness(w.split(" ")[-1])
            return banality(zipf_of(w, zipf["en"]), c)
        return max([own(word)] + [own(b) for b in wn.bases(word)])

    def score_de(word):
        def own(w):
            best = [en.lower() for en, _ in pairs["de"][w].most_common(MAX_TRANSLATIONS)] if w in pairs["de"] else []
            cs = [c for en in best if (c := wn.concreteness(en)) is not None][:2]
            return banality(zipf_of(w, zipf["de"]), sum(cs) / len(cs) if cs else None)
        return max([own(word)] + [own(b) for b in de_base.get(word, ())])

    scorers = {"en": score_en, "de": score_de}
    if args.show:
        for w in args.show:
            for lang in ("en", "de"):
                if w in pairs[lang]:
                    top = "; ".join(t for t, _ in pairs[lang][w].most_common(MAX_TRANSLATIONS))
                    print(f"{lang} {w:18} zipf={zipf_of(w, zipf[lang]):.2f} B={scorers[lang](w):3}  {top}")
        return

    for lang, name in (("en", "en-de"), ("de", "de-en")):
        rows = []
        for word in sorted(pairs[lang]):
            if zipf_of(word, zipf[lang]) <= 0:
                continue
            top = "; ".join(t for t, _ in pairs[lang][word].most_common(MAX_TRANSLATIONS))
            rows.append(f"{word}\t{scorers[lang](word)}\t{top}\n")
        path = args.out / f"{name}.tsv.gz"
        with open(path, "wb") as raw, gzip.GzipFile(fileobj=raw, mode="wb", mtime=0, filename="") as f:
            f.write("".join(rows).encode())
        hist = collections.Counter(int(r.split("\t")[1]) // 10 * 10 for r in rows)
        print(f"{path.name}: {len(rows)} entries, {path.stat().st_size // 1024} KiB, "
              + " ".join(f"{k}:{hist[k]}" for k in sorted(hist)))


if __name__ == "__main__":
    main()
