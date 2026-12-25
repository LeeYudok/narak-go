#!/bin/sh
set -eu

if git config --get core.hooksPath >/dev/null; then
  echo "core.hooksPath가 설정되어 있습니다. 기존 훅에 privacy-hook.ts 호출을 연결하세요." >&2
  exit 1
fi

hooks=$(git rev-parse --path-format=absolute --git-path hooks)
marker='# nk-privacy-hook'
for name in pre-commit pre-push; do
  path="$hooks/$name"
  if [ -L "$path" ] || { [ -e "$path" ] && ! grep -Fqx "$marker" "$path"; }; then
    echo "기존 $name 훅을 보존했습니다. privacy-hook.ts 호출을 수동으로 연결하세요." >&2
    exit 1
  fi
done

mkdir -p "$hooks"
for name in pre-commit pre-push; do
  path="$hooks/$name"
  cat > "$path" <<HOOK
#!/bin/sh
$marker
set -eu
root=\$(git rev-parse --show-toplevel)
exec bun "\$root/scripts/bun/privacy-hook.ts" "$name" "\$@"
HOOK
  chmod 755 "$path"
done
echo "민감정보 검사 pre-commit · pre-push 훅을 설치했습니다."
