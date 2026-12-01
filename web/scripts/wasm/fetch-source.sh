# Verify cached archives before extraction. A failed download never replaces
# a verified file, and independent containers can share an archive cache.
fetch_source() (
  file=$1 url=$2
  digest=$(awk -v name="${file##*/}" '$2 == name { print $1 }' "$root/web/scripts/wasm/sources.sha256")
  if [ ! -f "$file" ]; then
    temp=$(mktemp "${file}.XXXXXX")
    trap 'rm -f "$temp"' EXIT
    curl -fsSL --retry 3 --max-time 180 "$url" -o "$temp"
    printf '%s  %s\n' "$digest" "$temp" | sha256sum -c -
    mv "$temp" "$file"
  fi
  printf '%s  %s\n' "$digest" "$file" | sha256sum -c -
)
