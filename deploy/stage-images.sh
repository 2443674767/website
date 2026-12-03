#!/usr/bin/env bash
# Run via SSH with the release archive on stdin for the install command.
set -eu
cd "$1/releases"
action=$2
shift 2

recipe() {
    if [[ $1 == api ]]; then echo Dockerfile.api; else echo Dockerfile.service; fi
}

if [[ $action == inventory ]]; then
    for name in api content chat; do
        state=$(docker inspect -f '{{.State.Running}} {{.Config.Image}} {{.Image}}' "zhangyuan-$name-1" 2>/dev/null) || continue
        read -r running tag image <<< "$state"
        [[ $running == true && $tag == "zhangyuan-$name:"* ]] || continue
        old=${tag#*:}
        [[ $old =~ ^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$ ]] || continue
        binary=$(sha256sum "$old/$name" 2>/dev/null) || continue
        mode=$(stat -c %a "$old/$name") || continue
        dockerfile=$(sha256sum "$old/$(recipe "$name")" 2>/dev/null) || continue
        echo "$name $old $image ${binary%% *} $mode ${dockerfile%% *}"
    done
    exit 0
fi

[[ $action == install ]]
version=$1
shift
exec 9>.stage.lock
flock 9
stage=$(mktemp -d .stage.XXXXXX)
trap 'rm -rf -- "$stage"' EXIT
tar xzf - -C "$stage"
chmod 644 "$stage/manifest.json"
declare -A images=()
while [[ $# -gt 0 ]]; do
    name=$1 old=$2 digest=$3 mode=$4 image=$5
    shift 5
    # Staging can overlap an activation or cleanup. Request a full transfer if the source changed.
    cp -p "$old/$name" "$stage/$name" || exit 75
    printf '%s  %s\n' "$digest" "$stage/$name" | sha256sum --check --status || exit 75
    [[ $(stat -c %a "$stage/$name") == "$mode" ]] || exit 75
    images[$name]=$image
done
if [[ -d $version ]]; then
    diff -qr "$version" "$stage" || { echo 'Release version already staged with different content' >&2; exit 1; }
    exit 0
fi
for name in api content chat; do
    image=${images[$name]:--}
    tag="zhangyuan-$name:$version"
    if [[ $image != - ]] && docker tag "$image" "$tag"; then
        echo "Reused $tag from $image"
        continue
    fi
    args=(--network none -f "$stage/$(recipe "$name")" -t "$tag")
    if [[ $name != api ]]; then args+=(--build-arg "SERVICE=$name"); fi
    docker build "${args[@]}" "$stage"
done
docker build --network none -f "$stage/Dockerfile.nginx" -t "zhangyuan-nginx:$version" "$stage"
mv "$stage" "$version"
