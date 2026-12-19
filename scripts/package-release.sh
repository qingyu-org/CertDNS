#!/usr/bin/env bash
set -euo pipefail

version="${1:-}"
targets=(linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64)
if [[ -n "${2:-}" ]]; then
  case " ${targets[*]} " in
    *" $2 "*) targets=("$2") ;;
    *)
      echo "unsupported target: $2" >&2
      exit 2
      ;;
  esac
fi
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
if ! bash "$script_dir/validate-release-version.sh" "$version" >/dev/null; then
  echo "usage: $0 vMAJOR.MINOR.PATCH[-prerelease][+build] [os/arch]" >&2
  exit 2
fi

if [[ ! -f ui/dist/index.html ]]; then
  echo "ui/dist/index.html is missing; build the frontend before packaging" >&2
  exit 1
fi

release_version="${version#v}"
output_dir="dist/release"
rm -rf "$output_dir"
mkdir -p "$output_dir"

for target in "${targets[@]}"; do
  os="${target%/*}"
  arch="${target#*/}"
  package_name="qingyu-certdns_${version}_${os}_${arch}"
  package_dir="$output_dir/$package_name"
  extension=""
  if [[ "$os" == "windows" ]]; then
    extension=".exe"
  fi

  mkdir -p "$package_dir"
  GOOS="$os" GOARCH="$arch" CGO_ENABLED=0 go build -trimpath \
    -ldflags="-s -w -X qingyu-certdns/internal/app.AppVersion=${release_version}" \
    -o "$package_dir/qingyu-certdns$extension" .
  cp LICENSE THIRD_PARTY_LICENSES.md README.md README_zh.md "$package_dir"

  if [[ "$os" == "windows" ]]; then
    (cd "$output_dir" && zip -qr "${package_name}.zip" "$package_name")
  else
    tar -C "$output_dir" -czf "$output_dir/${package_name}.tar.gz" "$package_name"
  fi
  rm -rf "$package_dir"
done

(
  cd "$output_dir"
  shopt -s nullglob
  archives=(*.tar.gz *.zip)
  if ((${#archives[@]} > 0)); then
    sha256sum -- "${archives[@]}" | sort > checksums.txt
  fi
)
