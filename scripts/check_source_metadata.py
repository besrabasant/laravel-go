#!/usr/bin/env python3
"""Validate SPDX license and project-version headers on changed source files."""

# SPDX-License-Identifier: MIT
# Version: 1.0.0

from __future__ import annotations

import subprocess
import sys
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]
SOURCE_MARKERS = {
    ".c": "//",
    ".cc": "//",
    ".cpp": "//",
    ".css": "/*",
    ".go": "//",
    ".h": "//",
    ".hpp": "//",
    ".html": "<!--",
    ".java": "//",
    ".js": "//",
    ".jsx": "//",
    ".md": "<!--",
    ".mjs": "//",
    ".mod": "//",
    ".php": "//",
    ".py": "#",
    ".rs": "//",
    ".sh": "#",
    ".sql": "--",
    ".toml": "#",
    ".ts": "//",
    ".tsx": "//",
    ".xml": "<!--",
    ".yaml": "#",
    ".yml": "#",
}
EXCLUDED_PARTS = {
    "node_modules",
    "target",
    "vendor",
    "dist",
    "build",
}
LICENSE_BY_PATH = {
    Path("client/signal-crypto"): "AGPL-3.0-only",
}
LOCK_NAMES = {
    "Cargo.lock",
    "go.sum",
    "package-lock.json",
    "pnpm-lock.yaml",
    "yarn.lock",
}


def changed_paths() -> set[Path]:
    """Return changed, staged, and untracked repository paths."""
    paths: set[Path] = set()
    commands = (
        ("git", "diff", "--name-only", "--diff-filter=ACMRT", "HEAD"),
        ("git", "diff", "--cached", "--name-only", "--diff-filter=ACMRT"),
        ("git", "ls-files", "--others", "--exclude-standard"),
    )
    for command in commands:
        result = subprocess.run(command, cwd=ROOT, check=True, text=True, capture_output=True)
        paths.update(Path(line) for line in result.stdout.splitlines() if line)
    return paths


def is_first_party_source(path: Path) -> bool:
    """Return whether a changed path is a supported, authored text source file."""
    return (
        path.suffix.lower() in SOURCE_MARKERS
        and path.name not in LOCK_NAMES
        and not (set(path.parts) & EXCLUDED_PARTS)
    )


def expected_license(path: Path) -> str:
    """Return the first-party license assigned to this source boundary."""
    for directory, license_id in LICENSE_BY_PATH.items():
        if path.is_relative_to(directory):
            return license_id
    return "MIT"


def check_header(path: Path) -> str | None:
    """Return a diagnostic if a source file lacks either required header field."""
    full_path = ROOT / path
    try:
        lines = full_path.read_text(encoding="utf-8").splitlines()[:8]
    except (OSError, UnicodeError) as error:
        return f"{path}: cannot read text source: {error}"

    prefix = SOURCE_MARKERS[path.suffix.lower()]
    header = "\n".join(lines)
    license_id = expected_license(path)
    if f"SPDX-License-Identifier: {license_id}" not in header:
        return f"{path}: missing SPDX-License-Identifier: {license_id} in the first eight lines"
    if "Version: 1.0.0" not in header:
        return f"{path}: missing Version: 1.0.0 in the first eight lines"
    if prefix not in header:
        return f"{path}: headers must use the file format's comment syntax"
    return None


def main() -> int:
    """Check all changed first-party source files and report missing metadata."""
    files = sorted(path for path in changed_paths() if is_first_party_source(path))
    failures = [diagnostic for path in files if (diagnostic := check_header(path))]
    if failures:
        print("\n".join(failures), file=sys.stderr)
        return 1
    print(f"SPDX/version headers valid in {len(files)} changed source file(s).")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
