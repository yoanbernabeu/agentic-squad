fp() { git diff --no-ext-diff --no-textconv --no-color --no-renames --binary --full-index -U3 "$1" "$2" -- ":(literal)$3" | sed -E -e '/^index /d' -e 's/^@@ -[0-9]+(,[0-9]+)? \+[0-9]+(,[0-9]+)? @@.*$/@@/' | sha256sum | cut -c1-64; }
B=$(git merge-base <A> origin/main); N=$(git merge-base <H> origin/main)
{ git diff --name-only --no-renames "$B" <A>; git diff --name-only --no-renames "$N" <H>; } | LC_ALL=C sort -u | while IFS= read -r f; do
  a=-; git diff --quiet --no-renames "$B" <A> -- ":(literal)$f" || a=$(fp "$B" <A> "$f")
  h=-; git diff --quiet --no-renames "$N" <H> -- ":(literal)$f" || h=$(fp "$N" <H> "$f")
  printf '%s %s %s\n' "$a" "$h" "$f"
done
