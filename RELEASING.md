# Releasing lieuwe

Releases are built with [GoReleaser](https://goreleaser.com) (`.goreleaser.yaml`) and run
**manually by the maintainer** from this directory. There is no CI.

Each release publishes:

- `lieuwe_<version>_darwin_amd64.tar.gz` and `lieuwe_<version>_darwin_arm64.tar.gz` plus
  `checksums.txt` on the GitHub release of github.com/sjoerdsantema/lieuwe
- a Homebrew cask `Casks/lieuwe.rb` committed to github.com/sjoerdsantema/homebrew-tap, so users
  can run `brew install sjoerdsantema/tap/lieuwe`

lieuwe is published as a cask, not a formula, because GoReleaser v2.10+ deprecates `brews`.
Casks have no `test do` block. Check an install by hand with `lieuwe version` (see step 5).

## One-time setup

1. Install GoReleaser: `brew install goreleaser`.
2. Create the public repo **github.com/sjoerdsantema/lieuwe** and add it as the remote:
   `git remote add origin git@github.com:sjoerdsantema/lieuwe.git && git push -u origin master`.
3. Create the public repo **github.com/sjoerdsantema/homebrew-tap** with a `main` branch (an
   initial README commit is enough). GoReleaser writes `Casks/lieuwe.rb` into it.
4. Create GitHub tokens:
   - `GITHUB_TOKEN`: can create releases on `sjoerdsantema/lieuwe` (fine-grained: Contents read/write).
   - `HOMEBREW_TAP_GITHUB_TOKEN`: can push to `sjoerdsantema/homebrew-tap` (Contents read/write).

## Every release

1. Make sure `master` is clean and checks pass:
   `make fmt-check && make vet && make build`
2. Try a local build first. This publishes nothing and writes to `dist/`:
   `make snapshot`
3. Tag and push the tag (semver with a `v` prefix):
   ```sh
   git tag -a vX.Y.Z -m "lieuwe vX.Y.Z"
   git push origin master vX.Y.Z
   ```
4. Publish:
   ```sh
   export GITHUB_TOKEN=...               # lieuwe repo
   export HOMEBREW_TAP_GITHUB_TOKEN=...  # homebrew-tap repo
   make release
   ```
   This runs `goreleaser release --clean`. It builds both darwin archives, creates the GitHub
   release with a changelog generated from git, and commits the cask to the tap.
5. Check the install:
   ```sh
   brew update && brew install sjoerdsantema/tap/lieuwe   # or: brew upgrade lieuwe
   lieuwe version
   ```

If a release fails partway, delete the GitHub release (and the tag if needed), fix the problem,
and run step 3 again.

## Notes

- Binaries are not signed or notarized. The cask's post-install hook removes the
  `com.apple.quarantine` attribute so Gatekeeper doesn't block the first run.
- Version, commit and date are injected with `-ldflags -X` into `internal/buildinfo`.
- `dist/` is gitignored.
