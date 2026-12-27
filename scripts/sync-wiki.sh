#!/usr/bin/env bash
set -euo pipefail

# Run from the source checkout with a separate, clean GitHub Wiki clone.
dest=${1:?Usage: bash scripts/sync-wiki.sh WIKI_CHECKOUT}
[[ -f wiki/Home.md && -d "$dest/.git" && ! "$dest" -ef . ]]
[[ -z $(git -C "$dest" status --porcelain) ]] || { echo 'Wiki checkout has local changes' >&2; exit 1; }

marker='<!-- Generated from Luzi0390/Stellaweft/wiki -->'
for src in wiki/*.md; do
    page=${src##*/}
    [[ -f "$src" && ! -L "$src" && ! -L "$dest/$page" ]]
    # Keep guide links on main and use native routes for Wiki navigation.
    {
        sed -E 's|\]\(https://github\.com/Luzi0390/Stellaweft/blob/main/wiki/([A-Za-z0-9_.-]+)\.md([)#])|](https://github.com/Luzi0390/Stellaweft/wiki/\1\2|g' "$src"
        printf '\n%s\n' "$marker"
    } > "$dest/$page"
    git -C "$dest" add -- "$page"
done

# Only retire pages previously published by this workflow.
for file in "$dest"/*.md; do
    page=${file##*/}
    if [[ ! -e "wiki/$page" && -f "$file" && ! -L "$file" ]] && grep -Fxq "$marker" "$file"; then
        git -C "$dest" rm -- "$page"
    fi
done
git -C "$dest" diff --cached --check
