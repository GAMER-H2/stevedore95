#!/usr/bin/env python3
"""Check that every store app's image (amd64 and arm64) and icon exist online.

Nothing is pulled. Run it now and then: images do move and disappear.
"""
import json, pathlib, re, sys, urllib.error, urllib.parse, urllib.request
from concurrent.futures import ThreadPoolExecutor

ACCEPT = ", ".join(["application/vnd.oci.image.index.v1+json", "application/vnd.docker.distribution.manifest.list.v2+json",
                    "application/vnd.oci.image.manifest.v1+json", "application/vnd.docker.distribution.manifest.v2+json"])
UA = {"User-Agent": "catalog-check"}

def get(url, headers={}):
    return urllib.request.urlopen(urllib.request.Request(url, headers={**UA, **headers}), timeout=30)

def manifest(ref):
    first, _, rest = ref.partition("/")
    host, name = (first, rest) if rest and ("." in first or ":" in first) else ("docker.io", ref)
    name, _, tag = name.rpartition(":")
    if host == "docker.io":
        host, name = "registry-1.docker.io", name if "/" in name else "library/" + name
    url = f"https://{host}/v2/{name}/manifests/{tag}"
    try:
        return json.load(get(url, {"Accept": ACCEPT}))
    except urllib.error.HTTPError as e:
        if e.code != 401:
            raise
        p = dict(re.findall(r'(\w+)="([^"]*)"', e.headers["WWW-Authenticate"]))
    q = urllib.parse.urlencode({"service": p.get("service", ""), "scope": f"repository:{name}:pull"})
    t = json.load(get(p["realm"] + "?" + q))
    return json.load(get(url, {"Accept": ACCEPT, "Authorization": "Bearer " + (t.get("token") or t["access_token"])}))

def check(f):
    text, problems = f.read_text(), []
    defaults = dict(re.findall(r'- key: (\w+)\n.*\n.*\n\s+default: "([^"]*)"', text))
    for ref in re.findall(r"^\s+image: (\S+)", text, re.M):
        ref = re.sub(r"\$\{(\w+)\}", lambda m: defaults[m[1]], ref)
        try:
            archs = {m["platform"]["architecture"] for m in manifest(ref).get("manifests", [])}
            for a in {"amd64", "arm64"} - archs:
                problems.append(f"{ref}: no {a} image" if archs else f"{ref}: single-platform image")
                if not archs: break
        except Exception as e:
            problems.append(f"{ref}: {e}")
    icon = re.search(r"^  icon: (\S+)", text, re.M)[1]
    try:
        get(f"https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons/png/{icon}.png").close()
    except Exception as e:
        problems.append(f"icon {icon}: {e}")
    return f.stem, problems

files = sorted((pathlib.Path(__file__).parent.parent / "catalog").glob("*.yaml"))
bad = 0
with ThreadPoolExecutor(6) as pool:
    for name, problems in pool.map(check, files):
        print(("FAIL " if problems else "ok   ") + name, *problems, sep="\n     " if problems else "")
        bad += bool(problems)
sys.exit(bool(bad))
