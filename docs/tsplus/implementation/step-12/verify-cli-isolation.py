"""Verify that CLI and P11 state reference baselines retain their original bytes."""

import argparse
from pathlib import Path
import subprocess


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli-base", default="3ddf4713e2")
    parser.add_argument("--fourslash-base", default="800f98d126^")
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[4]
    reference = "tsc/testdata/baselines/reference/"
    checks = [
        ("CLI", args.cli_base, [reference + folder for folder in ("tsc", "tscWatch", "tsbuild", "tsbuildWatch")]),
        ("P11 fourslash state", args.fourslash_base, [reference + "fourslash/state"]),
    ]
    changed = False
    for label, revision, paths in checks:
        differences = subprocess.check_output(
            ["git", "diff", "--name-only", revision, "--", *paths], cwd=root, text=True
        ).splitlines()
        print(f"{label}: {len(differences)} changed reference files against {revision}")
        for path in differences:
            print(path)
        changed |= bool(differences)
    raise SystemExit(changed)


if __name__ == "__main__":
    main()
