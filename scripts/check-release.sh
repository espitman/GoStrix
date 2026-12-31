#!/usr/bin/env bash
# Rehearse a versioned Go install without publishing or caching a synthetic public version.
set -euo pipefail
cd "$(dirname "$0")/.."
version=${1:?usage: scripts/check-release.sh vX.Y.Z}
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 2
export GOWORK=off
go mod download
cached=$(go env GOMODCACHE)/cache/download
export PATH="$(go env GOROOT)/bin:$PATH" GOTOOLCHAIN=local
stage=$(mktemp -d)
trap 'chmod -R u+w "$stage"; rm -rf "$stage"' EXIT
export GOMODCACHE="$stage/mod" GOBIN="$stage/bin"
export GOPROXY="file://$stage/proxy,file://$cached" GONOSUMDB=github.com/espitman/GoStrix
export GOPRIVATE= GONOPROXY=none
python3 - "$stage" "$version" <<'PY'
from pathlib import Path
from datetime import datetime, timezone
from zipfile import ZipFile, ZIP_DEFLATED
import sys, json
root, version = Path(sys.argv[1]), sys.argv[2]
folder = root / "proxy/github.com/espitman/!go!strix/@v"
folder.mkdir(parents=True)
(folder/"list").write_text(version+"\n")
(folder/(version+".info")).write_text(json.dumps({"Version":version,"Time":datetime.now(timezone.utc).isoformat()}))
(folder/(version+".mod")).write_bytes(Path("go.mod").read_bytes())
with ZipFile(folder/(version+".zip"),"w",ZIP_DEFLATED) as z:
    for p in sorted(Path(".").rglob("*")):
        if p.parts[0] in {".git","dist","bin"} or p.is_symlink() or not p.is_file():
            continue
        if p.suffix in {".go",".tmpl",".sql",".mod",".sum",".md",".html",".css",".sh"} or p.name=="LICENSE":
            z.write(p,f"github.com/espitman/GoStrix@{version}/{p}")
PY
cd "$stage"
go install "github.com/espitman/GoStrix/cli/cmd/gostrix@$version"
cli="$GOBIN/gostrix"
"$cli" version | grep -F "CLI $version "
"$cli" new demo --module example.org/demo
cd demo
"$cli" generate module users
"$cli" generate type users/user-status
"$cli" generate dto users/create-user --request
"$cli" generate dto users/user --response
"$cli" generate guard users/ownership
"$cli" generate type money --common
"$cli" generate dto tenant-summary --response --common
test "$(go list -m -f '{{.Version}} {{if .Replace}}replaced{{else}}direct{{end}}' github.com/espitman/GoStrix)" = "$version direct"
"$cli" test -- -race
"$cli" build
"$cli" version | grep -F "library $version"
