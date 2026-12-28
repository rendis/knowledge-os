# The one way to read REPOSITORIES.md, for the scripts beside it. Not to be run.

# entries: "<repository><tab><line>" for each line of the list, also after an editor changes its Markdown.
# The repository is empty when the line has fields but does not start with a name.
entries() {
  awk '
    { name = $0 }
    /^[ \t]*([-*+][ \t]+)?\*\*/ || tolower($0) ~ /\|[ \t]*(seen|ref|from)[ \t]*:/ {
      sub(/^[ \t]*([-*+][ \t]+)?[*`]*/, "", name); sub(/[*`:|].*/, "", name); sub(/[ \t]+$/, "", name)
      print name "\t" $0
    }' "$domain/REPOSITORIES.md"
}

# entry <repository>: its line, or nothing. Fails, saying why, when the list does not say one thing.
entry() {
  local all found
  all=$(entries)
  found=$(NAME="$1" awk -F '\t' 'NF > 1 && $1 == "" { bad = 1 } $1 == ENVIRON["NAME"] { sub(/^[^\t]*\t/, ""); print; n++ }
    END { if (n > 1) { print n " lines in REPOSITORIES.md. Leave one"; exit 1 }
          if (!n && bad) { print "it has no line, and one of REPOSITORIES.md does not say of which repository it is"; exit 1 } }' <<<"$all") || { echo "${found##*$'\n'}"; return 1; }
  [ -z "$found" ] || field seen "$found" >/dev/null || { echo "its line needs one seen:"; return 1; }
  printf '%s' "$found"
}

# field <name> <line>: the first word of that field. Fails when it is not there once, with a value.
field() {
  KEY="$1" awk -F '|' '{ for (i = 2; i <= NF; i++) { part = $i; gsub(/`/, "", part); sub(/^[ \t]+/, "", part)
      if (match(tolower(part), "^" ENVIRON["KEY"] "[ \t]*:")) { n++; split(substr(part, RLENGTH + 1), words, " "); value = words[1] } } }
    END { print value; exit !(n == 1 && value != "") }' <<<"$2"
}
