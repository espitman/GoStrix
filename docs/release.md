# GoStrix release procedure

## Version v0.1.0

The library, CLI and templates share a single root module and version. Go 1.26.12 is the minimum for this release, including generated projects. The template and configuration schema versions are both 1. The project is distributed under the MIT license.

## Local verification

Run the following from the repository root with Bash, Python 3, Go, govulncheck, tar and shasum installed. Follow the [acceptance record](acceptance.md) for the optional database environment. Release acceptance requires the database scenarios to run.

```sh
go mod tidy -diff
go mod verify
go vet ./...
go build ./...
go test -race -count=1 ./...
govulncheck ./...
scripts/check-release.sh v0.1.0
scripts/package.sh v0.1.0
(cd dist/v0.1.0 && shasum -a 256 -c SHA256SUMS)
```

The install rehearsal keeps its synthetic version in an isolated, temporary module cache. The packaging script refuses to overwrite an existing release directory. Preserve prior artifacts outside dist before repeating a build. Each archive contains the CLI, MIT license, README and changelog. The binaries are unsigned. For macOS installations, building from the tagged Go module is also supported.

## Publication

Review the exact source revision, verify that the target tag is unused locally and remotely, and confirm that the packaged source matches the reviewed tree. After authorization, push the reviewed main revision, create an annotated v0.1.0 tag at that revision, and push that tag only. Create a GitHub release using the changelog, the four CLI archives and SHA256SUMS. Do not move published tags.

Use a new directory and clean module cache for public verification. Remove local proxy overrides and checksum exceptions. Run the following with the public Go proxy and checksum service available.

```sh
go install github.com/espitman/GoStrix/cli/cmd/gostrix@v0.1.0
gostrix version
gostrix new smoke --module example.org/smoke
cd smoke
gostrix generate module users
gostrix test -- -race
gostrix build
go list -m github.com/espitman/GoStrix
```

Confirm that both versions report v0.1.0. Check the published archive digests and compare the remote tag target with the reviewed commit. If verification fails, keep the release unannounced. For a defect in an already published tag, publish a corrected patch release and document the migration or rollback.
