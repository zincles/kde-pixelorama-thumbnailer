#!/usr/bin/env bash
set -euo pipefail
umask 022
cd -- "$(dirname -- "$0")"

package=kde-pixelorama-thumbnailer
target=${1:-raw}
tools=(go gcc g++ cmake make)

usage() {
    printf 'Usage: %s [raw | deb [--version VERSION] | arch [--version VERSION]]\n' "$0" >&2
    exit 1
}

case "$target" in
    raw) (( $# <= 1 )) || usage ;;
    deb) tools+=(dpkg dpkg-deb dpkg-query dpkg-shlibdeps qtpaths6 readlink find xargs) ;;
    arch) tools+=(makepkg tar gzip sha256sum fakeroot) ;;
    *) usage ;;
esac

if [[ "$target" != raw ]]; then
    case $# in
        1) tag=${RELEASE_TAG:-} ;;
        2) [[ -n "$2" && "$2" != -* ]] || usage; tag=$2 ;;
        3) [[ "$2" == --version && -n "$3" ]] || usage; tag=$3 ;;
        *) usage ;;
    esac
    if [[ -z "$tag" ]] && command -v git >/dev/null; then
        tag=$(git describe --tags --exact-match --match '[0-9]*' --match 'v[0-9]*' HEAD 2>/dev/null || true)
    fi
    if [[ -z "$tag" && -t 0 ]]; then
        read -r -p 'Package version (X.Y.Z or vX.Y.Z): ' tag || exit 1
    fi
    if [[ -z "$tag" ]]; then
        printf 'No package version found. Pass --version X.Y.Z or build from a version tag.\n' >&2
        exit 1
    fi
    number='(0|[1-9][0-9]*)'
    if [[ ! "$tag" =~ ^v?($number\.$number\.$number)$ ]]; then
        printf 'Invalid package version %q. Use X.Y.Z or vX.Y.Z without leading zeros.\n' "$tag" >&2
        exit 1
    fi
    version=${BASH_REMATCH[1]}
fi
for tool in "${tools[@]}"; do
    if ! command -v "$tool" >/dev/null; then
        printf 'Missing build dependency: %s\n' "$tool" >&2
        exit 1
    fi
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 130' INT
trap 'exit 143' HUP TERM

if [[ "$target" == arch ]]; then
    output="$PWD/bin/arch"
    mkdir -p "$output"
    archive="$package-$version.tar.gz"
    tar --transform "s|^|$package-$version/|" -czf "$work/$archive" \
        LICENSE build.sh go.mod src
    install -m 0644 src/packaging/arch/PKGBUILD "$work/PKGBUILD"
    checksum=$(sha256sum "$work/$archive")
    cd "$work"
    PKGDEST="$output" SRCDEST="$work" BUILDDIR="$work" \
        PXO_PACKAGE_VERSION="$version" PXO_SOURCE_SHA256="${checksum%% *}" \
        makepkg --cleanbuild --clean --force
    exit 0
fi

mkdir -p "$work/bridge" bin/raw/imageformats
go_arch=$(go env GOHOSTARCH)
CGO_ENABLED=0 GOOS=linux GOARCH="$go_arch" go build \
    -trimpath -buildvcs=false -ldflags='-s -w' \
    -o "bin/raw/$package" "./src/cmd/$package"
CGO_ENABLED=1 GOOS=linux GOARCH="$go_arch" go build \
    -trimpath -buildvcs=false -buildmode=c-archive \
    -o "$work/bridge/libpxo.a" ./src/qt-wrapper/bridge
cmake -S src/qt-wrapper -B "$work/cmake" -DCMAKE_BUILD_TYPE=Release \
    -DPXO_ARCHIVE="$work/bridge/libpxo.a"
cmake --build "$work/cmake" --parallel
install -m 0755 "$work/cmake/plugins/imageformats/libqpxo.so" bin/raw/imageformats/
if [[ "$target" == raw ]]; then
    exit 0
fi

stage="$work/debian/$package"
plugin_path=$(qtpaths6 --query QT_INSTALL_PLUGINS)
if [[ "$plugin_path" != /usr/* ]]; then
    printf 'Debian packaging requires the system Qt installation under /usr.\n' >&2
    exit 1
fi
plugin="$plugin_path/imageformats/libqpxo.so"
arch=$(dpkg --print-architecture)
install -Dm755 "bin/raw/$package" "$stage/usr/bin/$package"
install -Dm755 bin/raw/imageformats/libqpxo.so "$stage$plugin"
install -Dm644 src/packaging/pixelorama.thumbnailer "$stage/usr/share/thumbnailers/pixelorama.thumbnailer"
install -Dm644 "src/packaging/$package.xml" "$stage/usr/share/mime/packages/$package.xml"
doc="$stage/usr/share/doc/$package"
mkdir -p "$doc"
goroot=$(go env GOROOT)
go_license="$goroot/LICENSE"
if [[ ! -f "$go_license" ]]; then
    go_package=$(dpkg-query -S "$goroot/bin/go")
    go_license="/usr/share/doc/${go_package%%: *}/copyright"
fi
{
    printf '%s\nCopyright (C) the kde-pixelorama-thumbnailer contributors\nLicense: GPL-3.0-only\n\n' "$package"
    cat LICENSE
    printf '\nGo standard library\n\n'
    cat "$go_license"
} > "$doc/copyright"
mkdir -p "$stage/DEBIAN" bin/deb
cat > "$work/debian/control" <<EOF
Source: $package
Section: kde
Priority: optional
Maintainer: Zincles <zincles@localhost>

Package: $package
Architecture: any
Description: Pixelorama previews for KDE
EOF
shared=$(cd "$work" && dpkg-shlibdeps -O "debian/$package$plugin")
qt_core_path=$(readlink -f "$(qtpaths6 --query QT_INSTALL_LIBS)/libQt6Core.so.6")
qt_core=$(dpkg-query -S "$qt_core_path")
qt_core=${qt_core%%:*}
qt_version=$(qtpaths6 --query QT_VERSION)
qt_minor=${qt_version%.*}
depends='kio6 (>= 6.6.0), shared-mime-info'
IFS=, read -r -a libraries <<< "${shared#shlibs:Depends=}"
for library in "${libraries[@]}"; do
    library=${library# }
    if [[ "$library" == "$qt_core (>= "* ]]; then
        current=${library#"$qt_core (>= "}
        if dpkg --compare-versions "${current%)}" gt "$qt_minor"; then
            qt_minor=${current%)}
        fi
    elif [[ "$library" != "$qt_core" ]]; then
        depends+=", $library"
    fi
done
depends+=", $qt_core (>= $qt_minor)"
cat > "$stage/DEBIAN/control" <<EOF
Package: $package
Version: $version
Architecture: $arch
Maintainer: Zincles <zincles@localhost>
Section: kde
Priority: optional
Depends: $depends
Description: Pixelorama previews for KDE
 Shows first-frame thumbnails in Dolphin and opens PXO projects in Qt applications.
EOF
chmod 0644 "$stage/DEBIAN/control"
(cd "$stage" && find usr -type f -print0 | sort -z | xargs -0 md5sum > DEBIAN/md5sums)
dpkg-deb --root-owner-group --build "$stage" "bin/deb/${package}_${version}_${arch}.deb"
