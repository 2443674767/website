#!/bin/sh
# Invoked by the Mac's per-user LaunchAgent. Keep its executable and SSH
# credential helper outside the tree being synchronized.
set -eu
sync_dir="$HOME/.config/personal_hub/editor-sync"
export UNISON="$sync_dir/state"
exec > "$sync_dir/last-run.log" 2>&1
"$sync_dir/bin/unison" personal-hub -ui text -log=false -terse

# Copy committed history using Git's object protocol. Neither checkout's
# active branch, index, or in-progress rebase is shared as mutable files.
repo="$HOME/Code/web/my/personal_hub/website"
cd "$repo"
refs=$(git show-ref --head)
if [ -f "$sync_dir/saved-refs" ] && [ "$(cat "$sync_dir/saved-refs")" = "$refs" ]; then
    exit 0
fi
export GIT_SSH_COMMAND="$sync_dir/bin/ssh"
set -- '+HEAD:refs/editor-backup/HEAD' '+refs/heads/*:refs/editor-backup/heads/*' '+refs/tags/*:refs/editor-backup/tags/*'
if git show-ref --verify --quiet refs/stash; then
    set -- "$@" '+refs/stash:refs/editor-backup/stash'
fi
git push --quiet --atomic root@47.113.218.74:/opt/personal_hub/website "$@"
printf '%s\n' "$refs" > "$sync_dir/saved-refs.new"
mv "$sync_dir/saved-refs.new" "$sync_dir/saved-refs"
