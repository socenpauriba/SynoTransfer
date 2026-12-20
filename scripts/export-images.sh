#!/usr/bin/env bash
# Package the exact, tested registry objects on an isolated GitHub runner.
set -euo pipefail
test "${GITHUB_ACTIONS:-}" = true
test "${RUNNER_ENVIRONMENT:-}" = github-hosted
image=$1
digest=$2
version=$3
commit=$4
dest=$5
[[ "$digest" =~ ^sha256:[a-f0-9]{64}$ ]]
[[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?$ ]]
[[ "$commit" =~ ^[a-f0-9]{40}$ ]]
mkdir "$dest"
work=$(mktemp -d)
docker buildx imagetools inspect "$image@$digest" --raw > "$work/index.json"
echo "${digest#sha256:}  $work/index.json" | sha256sum -c -

for arch in amd64 arm64; do
  # The host may have pulled both platforms under the same tag. Select a
  # platform-specific manifest before exporting, even on a containerd store.
  platform=$(jq -er --arg arch "$arch" '
    [.manifests[] | select(.platform.os == "linux" and .platform.architecture == $arch)]
    | select(length == 1) | .[0].digest' "$work/index.json")
  [[ "$platform" =~ ^sha256:[a-f0-9]{64}$ ]]
  ref="$image@$platform"
  docker buildx imagetools inspect "$ref" --raw > "$work/$arch.json"
  echo "${platform#sha256:}  $work/$arch.json" | sha256sum -c -
  config=$(jq -er '.config.digest' "$work/$arch.json")
  docker pull --platform "linux/$arch" "$ref"
  tag="synotransfer:$version-$arch"
  archive="$dest/synotransfer-$version-docker-linux-$arch.tar.gz"
  docker tag "$ref" "$tag"
  docker image save --platform "linux/$arch" "$tag" | gzip -n > "$archive"

  # Older versions of Docker read manifest.json instead of the OCI index.
  # Verify the config they would load against the platform's registry digest.
  python3 -B - "$archive" "$tag" "$arch" "$commit" "$config" <<'PY'
import hashlib, json, sys, tarfile
archive, tag, arch, commit, config = sys.argv[1:]
with tarfile.open(archive, "r:gz") as package:
    entry, = json.load(package.extractfile("manifest.json"))
    raw = package.extractfile(entry["Config"]).read()
    info = json.loads(raw)
    if (entry["RepoTags"] != [tag] or info["architecture"] != arch or info["os"] != "linux"
            or "sha256:" + hashlib.sha256(raw).hexdigest() != config
            or info["config"]["Labels"]["org.opencontainers.image.revision"] != commit):
        sys.exit("Wrong architecture, tag, configuration or revision in Docker export")
PY

  docker image rm "$tag"
  docker image load --input "$archive"
  test "$(docker run --rm --network none --platform "linux/$arch" "$tag" version)" = "$version"
  id=$(docker create --platform "linux/$arch" "$tag")
  docker cp "$id:/synotransfer-source.tar.gz" "$work/$arch.tar.gz"
  docker rm "$id"
done

cmp "$work/amd64.tar.gz" "$work/arm64.tar.gz"
cp "$work/amd64.tar.gz" "$dest/synotransfer-source.tar.gz"
cd "$dest"
printf '%s@%s\n' "$image" "$digest" > image.txt
sha256sum *.tar.gz image.txt > SHA256SUMS
sha256sum -c SHA256SUMS
