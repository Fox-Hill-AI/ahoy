# Release Ahoy

Publishing a release makes it available to families from **New versions** in the Helm.
The Pi checks the signature and the program. A captain chooses when to install it.

## Before you build

1. Pick a version higher than the last public release. Use three numbers, such as `0.4.0`.
   Check existing tags and drafts so you don’t reuse a version.
2. Write the short note for parents in [news.txt](../deploy/news.txt). They’ll see up to 400 characters
   on their phone. In [notes.md](../deploy/notes.md), include any steps for people on the previous release.
3. Merge the changes. Wait for all [tests](../.github/workflows/test.yml) on that commit to pass.
   Record the commit ID. Build from a clean checkout of it.

## Build the draft

In GitHub, open **Actions → Release → Run workflow**. Select **main** and enter the version without the leading `v`.
Check that the [workflow](../.github/workflows/release.yml) ran on the commit you recorded.

The build makes a Pi card bundle, Linux programs and packages, Mac and Windows programs, and four hardware kits.
Only the signing step receives `AHOY_SIGNING_KEY` from the **release** environment.
The Pi trusts the [public key in the program](../internal/update/key.go). A fork needs its own key and release address.

For a local rehearsal on Linux, run the commands below from a clean checkout.
The kits come from Git’s current commit. The programs come from the working tree.
Without a signing key, the script skips the update list. These commands don’t publish anything.

```sh
out=$(mktemp -d)
sh test/hardware.sh
sh deploy/kits.sh "$out"
sh deploy/release.sh 0.4.0 "$out"
(cd "$out" && sha256sum -c SHA256SUMS)
```

## Check the draft

Download every file from the draft into a new directory. Use the same version and checkout as the build.
With GitHub CLI signed in as a maintainer, run these commands from the repository root.

```sh
version=0.4.0
out=$(mktemp -d)
gh release download "v$version" --dir "$out"
(cd "$out" && sha256sum -c SHA256SUMS)
go run ./deploy/sign verify "$version" "$out" deploy/news.txt
```

The last command checks the signature, release notes, download paths, sizes, and hashes of all three Linux programs.
It uses the same public key as the Pi. Check the card bundle and try the [hardware previews](../hardware/README.md).
If a check fails, leave the release in draft.

## Publish and check the Pi

Publish the draft as the latest stable release. Confirm the new tag points to the tested commit.
Check that the [public update list](https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/update.json)
and its [signature](https://github.com/Fox-Hill-AI/ahoy/releases/latest/download/update.json.sig) match the draft.

On a test Pi running an older release, [save a copy](install.md#backups) and [update from the Helm](build.md#when-theres-a-newer-ahoy).
Wait for the trial to finish. Confirm the version, keys, and phone line. Make a call in each direction.
Record what you tried and which checks still need physical hardware.
