#!/usr/bin/env python3
"""Judge translations from what sitechorus read back.

    translation-check.py CONTENT.json EDITION=SEGMENTS.json...   prints "passed" or "failed: <problems>"
    translation-check.py --self-test

CONTENT.json is `sitechorus content show <id> --json` of the original, and
each SEGMENTS.json is `sitechorus segments get <id> --edition <edition>
--json` for one language.

A language passes when its version exists and is up to date, and every part
that is not locked has a translation that keeps the original's placeholders
and is not the original text copied over. This checks presence, change and
placeholders, not which language the text is in; the reviewer judges that.
Parts whose original has no letters (such as a number) may stay as they are.
"""
import json
import re
import sys

MARKS = re.compile(r"</?\d+/?>")


def comparable(text):
    """The words of a part, without placeholders, case or spacing."""
    return " ".join(MARKS.sub(" ", text or "").lower().split())


def problems(content, edition, doc):
    found = []
    version = (content.get("translations", {}) or {}).get(edition, {}) or {}
    if not version.get("id"):
        found.append(f"no {edition} version")
    if version.get("status") != "up_to_date":
        found.append(f"{edition} status is {version.get('status')}")
    for part in doc.get("segments", []):
        if part.get("locked"):
            continue
        key, original, done = part.get("key"), part.get("text") or "", part.get("existing_translation")
        if not done:
            found.append(f"{edition} part {key} is not translated")
        elif sorted(MARKS.findall(done)) != sorted(MARKS.findall(original)):
            found.append(f"{edition} part {key} lost a placeholder")
        elif comparable(done) == comparable(original) and re.search(r"[a-z]", comparable(original)):
            found.append(f"{edition} part {key} is still the original text")
    return found


def verdict(found):
    return "passed" if not found else "failed: " + "; ".join(found)


def self_test():
    english = [
        ("title", "Watering tomatoes in the morning", {"fr": "Arroser les tomates le matin", "de": "Tomaten morgens gießen"}),
        ("blocks/0/h", "Why the morning is best", {"fr": "Pourquoi le matin est idéal", "de": "Warum der Morgen am besten ist"}),
        ("blocks/1/p", "Tomatoes drink most in the early hours, before the sun is high.",
         {"fr": "Les tomates boivent surtout tôt le matin, avant que le soleil soit haut.",
          "de": "Tomaten trinken am meisten früh am Morgen, bevor die Sonne hoch steht."}),
        ("blocks/2/p", "Read our <1>guide to good soil</1> before you plant them out.",
         {"fr": "Lisez notre <1>guide du bon sol</1> avant de les planter.",
          "de": "Lies unseren <1>Ratgeber für guten Boden</1>, bevor du sie auspflanzt."}),
    ]

    def doc(edition, changes=None):
        parts = []
        for key, text, done in english:
            parts.append({"key": key, "text": text, "existing_translation": (changes or {}).get(key, done[edition]), "locked": False})
        return {"segments": parts}

    both = {"translations": {"fr": {"id": 99, "status": "up_to_date"}, "de": {"id": 98, "status": "up_to_date"}}}
    cases = [
        ("a full French translation", both, "fr", doc("fr"), []),
        ("a full German translation", both, "de", doc("de"), []),
        ("English copied unchanged", both, "fr", doc("fr", {"blocks/1/p": english[2][1]}),
         ["fr part blocks/1/p is still the original text"]),
        ("English copied with other spacing and case", both, "de", doc("de", {"title": " watering  TOMATOES in the morning "}),
         ["de part title is still the original text"]),
        ("English copied around the placeholder", both, "fr", doc("fr", {"blocks/2/p": english[3][1]}),
         ["fr part blocks/2/p is still the original text"]),
        ("a lost placeholder", both, "fr", doc("fr", {"blocks/2/p": "Lisez notre guide du bon sol avant de les planter."}),
         ["fr part blocks/2/p lost a placeholder"]),
        ("a missing part", both, "de", doc("de", {"blocks/0/h": None}), ["de part blocks/0/h is not translated"]),
        ("a draft", {"translations": {"fr": {"id": 99, "status": "draft"}}}, "fr", doc("fr"), ["fr status is draft"]),
        ("no German version", {"translations": {"de": {"id": None, "status": "missing"}}}, "de", doc("de"),
         ["no de version", "de status is missing"]),
    ]
    locked = doc("fr", {"blocks/1/p": english[2][1]})
    locked["segments"][2]["locked"] = True
    cases.append(("a locked part left as it is", both, "fr", locked, []))
    failed = 0
    for name, content, edition, segments, want in cases:
        got = problems(content, edition, segments)
        if got != want:
            failed += 1
            print(f"self-test {name}: got {got}, want {want}", file=sys.stderr)
    if failed:
        sys.exit(1)
    print(f"self-test passed: {len(cases)} cases")


def main(argv):
    if argv == ["--self-test"]:
        self_test()
        return
    if len(argv) < 2 or any("=" not in a for a in argv[1:]):
        sys.exit(__doc__)

    def load(path):
        with open(path, encoding="utf-8") as f:
            return json.load(f)

    content = load(argv[0])
    found = []
    for arg in argv[1:]:
        edition, path = arg.split("=", 1)
        found += problems(content, edition, load(path))
    print(verdict(found))


if __name__ == "__main__":
    main(sys.argv[1:])
