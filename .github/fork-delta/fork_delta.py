#!/usr/bin/env python3
"""Generate a Markdown report of how a core-geth branch differs from upstream.

Every commit in BASE..HEAD is classified by its message, except those whose
subject starts with "DO NOT MERGE", which are left out:

  * "(cherry picked from commit <sha>)" or "Partial cherry-pick of
    go-ethereum <sha>" -> a pick of that go-ethereum commit.
  * anything else -> core-geth's own code.

Test files (*_test.go, testdata/, tests/) are listed but not diffed. For the
rest of the code:

  * a pick whose patch has the same `git patch-id --stable` as upstream's is
    reported as identical, with no diff;
  * any other pick is reported as an interdiff: upstream's patch against ours;
  * an own commit is reported with its full diff.

Each adapted pick is explained in three parts. What the upstream change does
comes from fork_delta.yml, next to this script. What core-geth takes and what
it leaves out come from the core-geth commit message: the paragraphs from the
one starting with "Not taken:" to the end are what it leaves out.

Warnings go to stderr: an adapted pick with no note in fork_delta.yml, a note
checked against a different interdiff, and a file that only upstream's commit
changes and the core-geth message does not name. With --check, any warning
makes the exit status 1.

The upstream commits must be reachable in REPO (for example with
`git fetch geth`, where geth is https://github.com/ethereum/go-ethereum).

Usage:
  fork_delta.py --repo PATH --base REV --head REV --title TITLE [--out FILE]
                [--notes FILE] [--check]
"""

import argparse
import datetime
import difflib
import hashlib
import os
import re
import subprocess
import sys

import yaml

UPSTREAM_URL = "https://github.com/ethereum/go-ethereum"
PICK_RES = [
    re.compile(r"cherry picked from commit ([0-9a-f]{7,40})"),
    re.compile(r"Partial cherry-pick of go-ethereum ([0-9a-f]{7,40})"),
]
PR_RE = re.compile(r"\(#(\d+)\)\s*$")
# Commits whose subject starts with this prefix are left out of the report,
# such as the one that adds the workflow publishing it.
SKIP_PREFIX = "DO NOT MERGE"


def is_test(path):
    return (
        path.endswith("_test.go")
        or "/testdata/" in path
        or path.startswith("testdata/")
        or path.startswith("tests/")
    )


class Git:
    def __init__(self, repo):
        self.repo = repo

    def __call__(self, *args, stdin=None):
        r = subprocess.run(
            ["git", "-C", self.repo, *args],
            input=stdin,
            capture_output=True,
            text=True,
        )
        if r.returncode != 0:
            sys.exit(f"git {' '.join(args)}: {r.stderr.strip()}")
        return r.stdout


def files_changed(git, rev):
    out = git("diff-tree", "--no-commit-id", "--name-only", "-r", rev + "^", rev)
    return [f for f in out.splitlines() if f]


def code_pathspec(files):
    return [f for f in files if not is_test(f)]


def patch(git, rev, files, context=3):
    if not files:
        return ""
    return git("diff", f"-U{context}", "--no-color", rev + "^", rev, "--", *files)


def patch_id(git, text):
    if not text:
        return ""
    out = git("patch-id", "--stable", stdin=text)
    return out.split()[0] if out else ""


def numstat(git, rev, files):
    if not files:
        return 0, 0
    add = rem = 0
    for line in git("diff", "--numstat", rev + "^", rev, "--", *files).splitlines():
        a, r, _ = line.split("\t", 2)
        if a != "-":
            add += int(a)
            rem += int(r)
    return add, rem


def split_by_file(text):
    """Split a -U0 patch into {path: [normalized lines]}."""
    files, cur = {}, None
    for line in text.splitlines():
        if line.startswith("diff --git "):
            cur = None
            continue
        if line.startswith("+++ "):
            path = line[4:]
            if path != "/dev/null":
                cur = path[2:] if path.startswith("b/") else path
                files.setdefault(cur, [])
            continue
        if line.startswith("--- "):
            path = line[4:]
            if path != "/dev/null":
                cur = path[2:] if path.startswith("a/") else path
                files.setdefault(cur, [])
            continue
        if cur is None or line.startswith(("index ", "new file", "deleted file", "similarity", "rename ", "old mode", "new mode")):
            continue
        if line.startswith("@@"):
            # Line numbers differ between the two trees; keep only the
            # function context git prints after the second @@.
            m = re.match(r"@@ [^@]* @@ ?(.*)", line)
            line = "@@ " + (m.group(1) if m else "")
        files[cur].append(line)
    return files


def norm(line):
    return line[:1] + " ".join(line[1:].split())


def interdiff(up_text, our_text):
    """Return (per-file interdiff text, files only upstream touched, counts)."""
    up, ours = split_by_file(up_text), split_by_file(our_text)
    out, up_only, ours_only_lines, up_only_lines = [], [], 0, 0
    for path in sorted(set(up) | set(ours)):
        a, b = up.get(path), ours.get(path)
        if b is None:
            n = sum(1 for l in a if l[:1] in "+-")
            up_only.append((path, n))
            up_only_lines += n
            continue
        a = a or []
        # Compare ignoring whitespace, as `git patch-id --stable` does, but
        # print the original lines.
        ka, kb = [norm(l) for l in a], [norm(l) for l in b]
        if ka == kb:
            continue
        d = ["--- upstream/" + path, "+++ core-geth/" + path]
        for group in difflib.SequenceMatcher(None, ka, kb, autojunk=False).get_grouped_opcodes(2):
            d.append("@@ … @@")
            for tag, i1, i2, j1, j2 in group:
                if tag == "equal":
                    d += [" " + l for l in b[j1:j2]]
                    continue
                d += ["-" + l for l in a[i1:i2]]
                d += ["+" + l for l in b[j1:j2]]
        for l in d[2:]:
            if l.startswith("+") and l[1:2] in "+-":
                ours_only_lines += 1
            elif l.startswith("-") and l[1:2] in "+-":
                up_only_lines += 1
        out.append("\n".join(d))
    return "\n".join(out), up_only, ours_only_lines, up_only_lines


def fence(text, lang="diff"):
    ticks = "```"
    while ticks in text:
        ticks += "`"
    return f"{ticks}{lang}\n{text.rstrip()}\n{ticks}"


def resolve_pick(git, body):
    for rx in PICK_RES:
        m = rx.findall(body)
        if m:
            short = m[-1]
            full = subprocess.run(
                ["git", "-C", git.repo, "rev-parse", "--verify", "--quiet", short + "^{commit}"],
                capture_output=True,
                text=True,
            ).stdout.strip()
            if not full:
                sys.exit(f"upstream commit {short} is not in the repository; fetch go-ethereum first")
            return full, rx is PICK_RES[1]
    return None, False


TRAILER_RE = re.compile(r"^(Co-authored-by|Signed-off-by|\(cherry picked from commit|Partial cherry-pick of go-ethereum)", re.I)
MD_ESCAPE_RE = re.compile(r"([\\*_\[\]<>#|])")


def own_text(body, upstream_body=None):
    """Return the part of a commit message written for core-geth.

    For a pick, the lines that also appear in the upstream commit message are
    dropped, so what remains is the explanation of the adaptation.
    """
    up = set(l.strip() for l in (upstream_body or "").splitlines() if l.strip())
    lines = [l for l in body.splitlines() if not TRAILER_RE.match(l) and l.strip() not in up]
    return re.sub(r"\n{3,}", "\n\n", "\n".join(lines)).strip()


# Words in a commit message that name code: calls, paths, dotted names,
# snake_case, camelCase and PascalCase with an inner capital, and hex values.
CODE_RE = re.compile(
    r"[A-Za-z_][\w.]*\([^()\s]*(?:,\s*[^()\s]+)*\)"
    r"|(?<![\w/])[\w.*-]+(?:/[\w.*-]+)+(?![\w/])"
    r"|\b[A-Za-z_]\w*(?:\.[A-Za-z_]\w*)+\b"
    r"|\b[A-Za-z]\w*_\w+\b"
    r"|\b[a-z][a-z0-9]*[A-Z][\w]*"
    r"|\b[a-z]+\d+[a-z0-9]*\b"
    r"|\b(?:confp|ctypes|coregeth|legacypool|blobpool|ethapi|genesisT)\b"
    r"|\b[A-Z][a-z0-9]+[A-Z][\w]*"
    r"|\b[A-Z]{2,}[a-z]+[A-Z][\w]*"
    r"|\b0x[0-9a-fA-F]+\b"
    r"|\b[A-Za-z_]\w*=\w+\b"
)
SRC_DIRS = ("core", "params", "eth", "internal", "cmd", "consensus", "signer", "accounts", "crypto", "miner", "ethclient", "tests", "trie", "rpc")
PROTECTED_RE = re.compile(r"(`[^`]+`|https?://\S+[\w/])")


def is_code(tok):
    if "/" not in tok or "(" in tok:
        return True
    parts = tok.split("/")
    return (
        parts[0] in SRC_DIRS
        or re.search(r"\.\w+$", tok) is not None
        or any(re.search(r"[a-z][A-Z]|[A-Z][a-z]+[A-Z]|_|\d", p) for p in parts)
    )


def inline(text):
    """Escape a line of prose for Markdown, set code names in backticks and
    link bare PR numbers, which refer to go-ethereum."""
    out = []
    for i, seg in enumerate(PROTECTED_RE.split(text)):
        if i % 2:
            out.append(seg)
            continue
        pos = 0
        for m in CODE_RE.finditer(seg):
            tok = m.group(0).rstrip(".")
            if not is_code(tok):
                continue
            out.append(plain(seg[pos:m.start()]))
            out.append(f"`{tok}`")
            pos = m.start() + len(tok)
        out.append(plain(seg[pos:]))
    return "".join(out)


def plain(t):
    t = MD_ESCAPE_RE.sub(r"\\\1", t)
    return re.sub(r"(?<![\w/])\\#(\d{4,6})\b", lambda m: f"[#{m.group(1)}]({UPSTREAM_URL}/pull/{m.group(1)})", t)


def prose(text):
    """Render a wrapped commit message as Markdown paragraphs and lists."""
    out = []
    for para in re.split(r"\n\s*\n", text):
        items, cur = [], None
        for line in para.splitlines():
            line = line.strip()
            if line.startswith("- "):
                cur = [line[2:]]
                items.append(cur)
            elif cur is not None:
                cur.append(line)
            else:
                items.append([line]) if not items else items[-1].append(line)
        is_list = para.lstrip().startswith("- ")
        for item in items:
            out.append(("- " if is_list else "") + inline(" ".join(item)))
        out.append("")
    return "\n".join(out).strip()


def upstream_link(sha, subject):
    pr = PR_RE.search(subject)
    s = f"[`{sha[:9]}`]({UPSTREAM_URL}/commit/{sha})"
    if pr:
        s += f" ([#{pr.group(1)}]({UPSTREAM_URL}/pull/{pr.group(1)}))"
    return s


NOT_TAKEN_RE = re.compile(r"^Not taken:\s*", re.M)
ADAPTED_RE = re.compile(r"^Adapted for core-geth:\s*")


def split_note(note):
    """Split a pick's core-geth text into (taken, not taken)."""
    m = NOT_TAKEN_RE.search(note)
    taken, out = (note[: m.start()], note[m.end():]) if m else (note, "")
    stripped = ADAPTED_RE.sub("", taken.strip())
    if stripped != taken.strip():
        stripped = capitalize(stripped)
    return stripped, capitalize(out.strip())


def capitalize(text):
    """Capitalize the first word unless it names code."""
    first = text.split(None, 1)[0] if text.strip() else ""
    if re.fullmatch(r"[a-z]+[,:]?", first):
        return text[:1].upper() + text[1:]
    return text


def interdiff_hash(text, up_only):
    h = hashlib.sha256(text.encode())
    for path, n in up_only:
        h.update(f"\n{path} {n}".encode())
    return h.hexdigest()[:12]


def find_note(notes, sha):
    for key, note in notes.items():
        if sha.startswith(str(key)):
            return note
    return None


def anchor(i):
    return f"c{i:02d}"


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--repo", required=True)
    ap.add_argument("--base", required=True)
    ap.add_argument("--head", required=True)
    ap.add_argument("--title", required=True)
    ap.add_argument("--out")
    ap.add_argument("--notes", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), "fork_delta.yml"))
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--repo-url", default="https://github.com/etclabscore/core-geth", help="GitHub repository the commit links point to")
    args = ap.parse_args()

    with open(args.notes) as f:
        notes = (yaml.safe_load(f) or {}).get("picks") or {}
    warnings = []

    git = Git(args.repo)
    base = git("rev-parse", args.base).strip()
    head = git("rev-parse", args.head).strip()
    script = os.path.abspath(__file__)
    with open(script, "rb") as f:
        script_sha = hashlib.sha256(f.read()).hexdigest()[:16]
    with open(args.notes, "rb") as f:
        notes_sha = hashlib.sha256(f.read()).hexdigest()[:16]

    entries = []
    revs = [
        rev
        for rev in git("rev-list", "--reverse", f"{base}..{head}").split()
        if not git("log", "-1", "--format=%s", rev).startswith(SKIP_PREFIX)
    ]
    for i, rev in enumerate(revs, 1):
        subject = git("log", "-1", "--format=%s", rev).strip()
        body = git("log", "-1", "--format=%b", rev)
        files = files_changed(git, rev)
        code = code_pathspec(files)
        tests = [f for f in files if is_test(f)]
        add, rem = numstat(git, rev, code)
        up, partial = resolve_pick(git, body)
        e = dict(i=i, rev=rev, subject=subject, body=body, code=code, tests=tests, add=add, rem=rem, up=up, partial=partial)
        if up is None:
            e["note"] = own_text(body)
            e["kind"] = "own" if code else "own-tests"
            e["diff"] = patch(git, rev, code)
        else:
            up_files = code_pathspec(files_changed(git, up))
            up_subject = git("log", "-1", "--format=%s", up).strip()
            e["up_subject"] = up_subject
            e["note"] = own_text(body, git("log", "-1", "--format=%B", up))
            same = patch_id(git, patch(git, up, up_files)) == patch_id(git, patch(git, rev, code))
            text, up_only, plus, minus = interdiff(patch(git, up, up_files, 0), patch(git, rev, code, 0))
            if same and not partial:
                e["kind"] = "identical"
            elif plus == 0 and minus == 0 and not up_only:
                e["kind"] = "equivalent"
                e["diff"] = patch(git, rev, code)
            else:
                e["kind"] = "adapted"
                e.update(interdiff=text, up_only=up_only, plus=plus, minus=minus)
                e["taken"], e["not_taken"] = split_note(e["note"])
                h = interdiff_hash(text, up_only)
                n = find_note(notes, up)
                where = f"{rev[:9]} ({up_subject})"
                if n is None:
                    warnings.append(f"{where}: no note for {up[:12]} in {os.path.basename(args.notes)}, interdiff {h}")
                else:
                    e["upstream_note"] = n.get("upstream", "")
                    e["stale"] = str(n.get("interdiff")) != h
                    if e["stale"]:
                        warnings.append(f"{where}: note for {up[:12]} was checked against interdiff {n.get('interdiff')}, now {h}")
                for path, _ in up_only:
                    stem = os.path.splitext(os.path.basename(path))[0]
                    if stem not in e["note"]:
                        warnings.append(f"{where}: {path} is changed only upstream and the commit message does not name it")
        entries.append(e)

    kinds = {k: [e for e in entries if e["kind"] == k] for k in ("identical", "equivalent", "adapted", "own", "own-tests")}
    own_lines = sum(e["add"] + e["rem"] for e in kinds["own"])
    ad_plus = sum(e["plus"] for e in kinds["adapted"])
    ad_minus = sum(e["minus"] for e in kinds["adapted"])

    o = []
    w = o.append
    w(f"# {args.title}\n")
    w("> Generated by `fork_delta.py`. Do not edit by hand: regenerate it instead.\n")
    w("| | |\n|---|---|")
    w(f"| Base | `{base}` |")
    w(f"| Head | [`{head}`]({args.repo_url}/commit/{head}) |")
    w(f"| Upstream | {UPSTREAM_URL} |")
    w(f"| Generated | {datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%d %H:%M UTC')} |")
    w(f"| Script | `fork_delta.py`, sha256 `{script_sha}…` |")
    w(f"| Notes | `{os.path.basename(args.notes)}`, sha256 `{notes_sha}…` |")
    w("")
    w("To reproduce, fetch go-ethereum into the same repository and run:\n")
    w(fence(f"python3 fork_delta.py --repo . --base {base[:12]} --head {head[:12]} --title '{args.title}'", "sh"))
    w("")
    w("## How to read this report\n")
    w("Each commit of the branch falls into one of these groups. Test code (`*_test.go`, `testdata/`, `tests/`) is listed per commit but not shown.\n")
    w("- **Identical pick:** a go-ethereum commit whose non-test patch has the same `git patch-id --stable` as ours. Nothing to review beyond upstream.")
    w("- **Equivalent pick:** a go-ethereum commit whose added and removed lines match ours, while the surrounding context or the enclosing function names differ, because core-geth's code around them differs. Nothing to review beyond upstream. Its section shows the diff collapsed.")
    w("- **Adapted pick:** a go-ethereum commit applied with changes. The report shows an *interdiff*: a diff from upstream's patch to ours, ignoring line numbers and context. In it, a line starting with `-` is in upstream's patch and not in ours, and a line starting with `+` is in ours and not in upstream's; the second character is the patch's own `+`/`-`. Lines starting with `@@` inside the patches name the enclosing function; `@@ … @@` separates parts of the interdiff. Files that upstream's commit touches and ours does not are listed apart. Each one starts with what the upstream change does, what core-geth takes and how, and what it leaves out and why. The first part is a note kept with the script, checked against the interdiff shown. The other two are the core-geth part of the commit message.")
    w("- **Own code:** core-geth commits with no upstream counterpart, shown in full after the rationale from their commit message.")
    w("- **Own tests:** core-geth commits that only add tests.\n")
    w("## Summary\n")
    w("| Group | Commits | Non-test lines to review |\n|---|---:|---|")
    w(f"| Identical picks | {len(kinds['identical'])} | 0 |")
    w(f"| Equivalent picks | {len(kinds['equivalent'])} | 0 |")
    w(f"| Adapted picks | {len(kinds['adapted'])} | {ad_plus} only in core-geth, {ad_minus} only in upstream |")
    w(f"| Own code | {len(kinds['own'])} | {own_lines} (added + removed) |")
    w(f"| Own tests | {len(kinds['own-tests'])} | 0 |")
    w("")
    w("| # | Commit | Subject | Group | Upstream | Non-test +/− |\n|---:|---|---|---|---|---:|")
    label = {"identical": "identical pick", "equivalent": "equivalent pick", "adapted": "adapted pick", "own": "own code", "own-tests": "own tests"}
    for e in entries:
        upl = upstream_link(e["up"], e["up_subject"]) if e["up"] else ""
        subj = e["subject"].replace("|", "\\|")
        if e["kind"] in ("adapted", "own", "equivalent"):
            subj = f"[{subj}](#{anchor(e['i'])})"
        w(f"| {e['i']} | [`{e['rev'][:9]}`]({args.repo_url}/commit/{e['rev']}) | {subj} | {label[e['kind']]}{' (partial)' if e['partial'] else ''} | {upl} | +{e['add']} −{e['rem']} |")
    w("")

    def details(e):
        w(f"<a id=\"{anchor(e['i'])}\"></a>\n### {e['i']}. {e['subject']}\n")
        group = {"adapted": "Adapted pick", "equivalent": "Equivalent pick", "own": "Own code"}[e["kind"]]
        w(f"{group}{' (partial)' if e['partial'] else ''}. Commit [`{e['rev'][:12]}`]({args.repo_url}/commit/{e['rev']})" + (f", from {upstream_link(e['up'], e['up_subject'])}" if e["up"] else "") + ".\n")
        if e["kind"] == "adapted":
            if e.get("upstream_note"):
                w("**What upstream does**\n")
                if e.get("stale"):
                    w("> This summary was checked against an earlier version of this pick.\n")
                w(prose(e["upstream_note"]) + "\n")
            if e["taken"]:
                w("**What core-geth takes**\n")
                w(prose(e["taken"]) + "\n")
            if e["not_taken"]:
                w("**What stays out**\n")
                w(prose(e["not_taken"]) + "\n")
        elif e.get("note") and e["up"]:
            w("**Adaptation**\n")
            w(prose(split_note(e["note"])[0]) + "\n")
        elif e.get("note"):
            w("**Rationale**\n")
            w(prose(e["note"]) + "\n")
        if e["body"].strip() and e["up"]:
            w("<details><summary>Full commit message</summary>\n")
            w(fence(e["body"].strip(), "text"))
            w("\n</details>\n")
        if e["tests"]:
            w("Tests: " + ", ".join(f"`{t}`" for t in e["tests"]) + "\n")

    w("## Commits\n")
    w("Adapted picks, own code and equivalent picks, in branch order. Identical picks and own tests are only in the table above.\n")
    for e in entries:
        if e["kind"] not in ("adapted", "own", "equivalent"):
            continue
        details(e)
        if e["kind"] == "own":
            w(fence(e["diff"]))
        elif e["kind"] == "adapted":
            if e["interdiff"].strip():
                w(f"Interdiff: {e['plus']} lines only in core-geth, {e['minus'] - sum(n for _, n in e['up_only'])} only in upstream.\n")
                w(fence(e["interdiff"]))
            else:
                w("Every file this commit changes matches upstream's patch.\n")
            if e["up_only"]:
                w("\n<details><summary>Files upstream's commit changes and this one leaves out</summary>\n")
                for path, n in e["up_only"]:
                    w(f"- `{path}` ({n} lines)")
                w("\n</details>\n")
        else:
            w("The added and removed lines match upstream's patch. Only the context around them differs.\n")
            if e["diff"].strip():
                n = sum(1 for l in e["diff"].splitlines() if l[:1] in "+-" and not l.startswith(("+++", "---")))
                w(f"<details><summary>Diff ({n} changed lines)</summary>\n")
                w(fence(e["diff"]))
                w("\n</details>\n")
        w("")

    w("## Own tests\n")
    for e in kinds["own-tests"]:
        w(f"- [`{e['rev'][:9]}`]({args.repo_url}/commit/{e['rev']}) {e['subject']}: " + ", ".join(f"`{t}`" for t in e["tests"]))
    w("")

    text = "\n".join(o)
    for msg in warnings:
        print("warning:", msg, file=sys.stderr)
    if args.out:
        with open(args.out, "w") as f:
            f.write(text)
    else:
        sys.stdout.write(text)
    if args.check and warnings:
        sys.exit(1)


if __name__ == "__main__":
    main()
