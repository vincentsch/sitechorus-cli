#!/usr/bin/env python3
"""Fill a segments document with fixed translations, for setup and
reference scripts.

    fill-parts.py TODO.json MAP.json > DONE.json

MAP is a JSON object from an original text to its translation. Every part
that is not locked needs one; a missing one is an error, so a reference
solution never sends English copied over by accident.
"""
import json
import sys


def main(argv):
    if len(argv) != 2:
        sys.exit(__doc__)
    with open(argv[0], encoding="utf-8") as f:
        doc = json.load(f)
    with open(argv[1], encoding="utf-8") as f:
        mapping = json.load(f)
    missing = []
    for part in doc.get("segments", []):
        if part.get("locked") or part.get("text") is None:
            continue
        text = part["text"]
        if text not in mapping:
            missing.append(f"{part.get('key')}: {text!r}")
            continue
        part["text"] = mapping[text]
    if missing:
        sys.exit("no translation for:\n  " + "\n  ".join(missing))
    json.dump(doc, sys.stdout, ensure_ascii=False, indent=2)
    print()


if __name__ == "__main__":
    main(sys.argv[1:])
