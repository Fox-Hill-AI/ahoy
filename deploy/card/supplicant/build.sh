#!/bin/bash
# Builds wpa_supplicant for the memory card, as one static arm64 program: it joins the home Wi-Fi, and opens the box's own.
# With it come hostapd, wpa_cli and hostapd_cli, for tests only.
# Usage: deploy/card/supplicant/build.sh OUT
# It needs Ubuntu 24.04 on amd64, about a minute, and once, as root:
#   apt-get install -y gcc-aarch64-linux-gnu libc6-dev-arm64-cross dpkg-dev make perl flex bison pkg-config file curl qemu-user-static
# Every source has its SHA-256 below. Downloads stay in AHOY_SOURCES, or ~/.cache/ahoy-supplicant. Keep that folder: Ubuntu
# removes older files from its archive, and whoever passes on a card has to be able to pass on these sources too.
set -euo pipefail
export LC_ALL=C TZ=UTC
umask 022

[ $# = 1 ] || { sed -n 4p "$0" >&2; exit 1; }
dl=$(realpath -m "${AHOY_SOURCES:-${XDG_CACHE_HOME:-$HOME/.cache}/ahoy-supplicant}")
out=$(realpath -m "$1")
work=$(mktemp -d "${TMPDIR:-/tmp}/wpa-build.XXXXXX")
trap 'rm -rf "$work"' EXIT

say() { printf '\n== %s\n' "$*"; }
die() { printf 'build.sh: %s\n' "$*" >&2; exit 1; }

# ---------------------------------------------------------------- versions

wpa=wpa_2.11-2ubuntu2             # newest wpa in Ubuntu on 2026-12-23
ssl=openssl_3.5.5-1ubuntu3.8      # 26.04 LTS with its security fixes
nl=libnl3_3.12.0                  # 26.04 LTS

# The date inside the programs: that of the newest Ubuntu change used here.
export SOURCE_DATE_EPOCH=1795586767     # 2026-11-25 06:06:07 UTC

target=aarch64-linux-gnu
gcc_pkg="gcc-13-aarch64-linux-gnu 13.3.0-6ubuntu2~24.04.2cross1"
libc_pkg="libc6-dev-arm64-cross 2.39-0ubuntu8cross1"
binutils_pkg="binutils-aarch64-linux-gnu 2.42-4ubuntu2.12"

# Another compiler or C library also works, but gives other bytes.
for p in "$gcc_pkg" "$libc_pkg" "$binutils_pkg"; do
    have=$(dpkg-query -W -f '${Version}' "${p% *}" 2>/dev/null) || have=none
    [ "$have" = "${p#* }" ] || [ "${ANY_TOOLCHAIN:-}" = 1 ] ||
        die "expected ${p% *} ${p#* }, found $have (ANY_TOOLCHAIN=1 to go on)"
done

# --------------------------------------------------------------- downloads

ubuntu=http://archive.ubuntu.com/ubuntu/pool/main
snapshot=https://snapshot.ubuntu.com/ubuntu/20261223T000000Z/pool/main
yocto=https://raw.githubusercontent.com/openembedded/openembedded-core/wrynose/meta/recipes-connectivity/wpa-supplicant/wpa-supplicant

# fetch SHA256 FILE URL...    the first address that gives the right file wins
fetch() {
    local sum=$1 file=$dl/$2 url; shift 2
    mkdir -p "$dl"
    for url in "" "$@"; do
        [ -z "$url" ] || curl -fsSL --retry 3 -m 100 -o "$file" "$url" || continue
        [ -f "$file" ] && echo "$sum  $file" | sha256sum -c --status && return
    done
    die "no good copy of ${file##*/}"
}
from_ubuntu() { fetch "$1" "${2##*/}" "$ubuntu/$2" "$snapshot/$2"; }

say "sources"
from_ubuntu 44a0770c7e1d5a683ce1aabda03a0db1ffbe6d78f25d8896251e9e07c95b8efc w/wpa/$wpa.dsc
from_ubuntu 9f1109e2aef8e591004bec8e9d8dd363be61c2edaf99f4cc14e35b74316d5a45 w/wpa/wpa_2.11.orig.tar.xz
from_ubuntu 7d4e1a760dc86bd148f69cf734ed8adb68056364f829da6eb987b6b58f9ea705 w/wpa/$wpa.debian.tar.xz
from_ubuntu 6d53b899cb183a9f3518e758a21968f4ed8406bfbb0f33b772e58d87a788f9d4 o/openssl/$ssl.dsc
from_ubuntu b28c91532a8b65a1f983b4c28b7488174e4a01008e29ce8e69bd789f28bc2a89 o/openssl/openssl_3.5.5.orig.tar.gz
from_ubuntu eaef5b1054b84b8d1e6c61c9fc8867828be5ce686d0221580faf8bdc16489da9 o/openssl/openssl_3.5.5.orig.tar.gz.asc
from_ubuntu bbea4a7ca0f9701ab85de0bd86dd6e4ba7f9f043dfc7e61efdf7785f4c3dc6b0 o/openssl/$ssl.debian.tar.xz
from_ubuntu fc51ca7196f1a3f5fdf6ffd3864b50f4f9c02333be28be4eeca057e103c0dd18 libn/libnl3/$nl.orig.tar.gz

# Upstream's fixes for its advisory 2026-1 (CVE-2026-58374), which Ubuntu's
# 2.11 does not have yet, in the form Yocto uses for the same version 2.11.
ml=(9736e453f80bab376ca3e1a18344c735b4053d4b2be30b4b93ff129ea757323f
    e4a1ad19c466f47f6280b89adc2655e6fdd80b50fdc45b729cb08fe7b43ed1af
    716334a9c45b1ac563df834c6f01ac26483f3a72492f86f1ae3c5bce61fa8206
    a7334e9fb2997e4d5610847adb61d1392c3c64d8684a90606feccf5a2d62602a
    753ca41598f923135f8acbc7d561d6b06744d3d22b154a5152e3140cf9f6ca90)
for i in 1 2 3 4 5; do
    fetch "${ml[i-1]}" CVE-2026-58374-$i.patch "$yocto/CVE-2026-58374-$i.patch"
done

# ----------------------------------------------------------------- unpack
# dpkg-source checks the files once more and applies all of Ubuntu's patches.

say "unpack and patch"
for p in wpa:$wpa openssl:$ssl; do
    dpkg-source --no-check -x "$dl/${p#*:}.dsc" "$work/${p%%:*}" >"$work/unpack.log" 2>&1 ||
        { cat "$work/unpack.log"; die "cannot unpack ${p#*:}"; }
done
# Debian's only change to libnl is the name of a settings folder we do not use.
mkdir "$work/nl"
tar -xzf "$dl/$nl.orig.tar.gz" -C "$work/nl" --strip-components=1
cd "$work/wpa"
# Needed on the Raspberry Pi: 2.11 as released can not log in with brcmfmac.
grep -q 0015-Revert-Mark-authorization-completed debian/patches/series ||
    die "Ubuntu's brcmfmac fix is missing"
for i in 1 2 3 4 5; do
    patch -p1 --fuzz=0 --no-backup-if-mismatch <"$dl/CVE-2026-58374-$i.patch"
done

# Two fixes written here from upstream's advisories, because the commits
# themselves could not be fetched. Drop both with the move to 2.12 or newer.
#  - 2026-3: an access point can crash wpa_supplicant by putting an anti-clogging
#    token element into its SAE answer (write through a NULL pointer).
#  - 2026-2 (CVE-2026-78807): a cached key must belong to this very network and
#    kind of login before it is used.
patch -p1 --fuzz=0 --no-backup-if-mismatch <<'EOF'
--- a/src/common/sae.c
+++ b/src/common/sae.c
@@ -1880,6 +1880,8 @@ static void sae_parse_token_container(struct sae_data *sae,
 		    pos, end - pos);
 	if (!sae_is_token_container_elem(pos, end))
 		return;
+	if (!token || !token_len)
+		return; /* the station side does not expect a token here */
 	*token = pos + 3;
 	*token_len = pos[1] - 1;
 	wpa_hexdump(MSG_DEBUG, "SAE: Anti-Clogging Token (in container)",
--- a/src/rsn_supp/wpa.c
+++ b/src/rsn_supp/wpa.c
@@ -321,7 +321,7 @@ static int wpa_supplicant_get_pmk(struct wpa_sm *sm,
 		 * matching PMKSA cache entry here. */
 		sm->cur_pmksa = pmksa_cache_get(sm->pmksa, src_addr,
 						sm->own_addr, pmkid,
-						NULL, 0);
+						sm->network_ctx, sm->key_mgmt);
 		if (sm->cur_pmksa) {
 			wpa_dbg(sm->ctx->msg_ctx, MSG_DEBUG,
 				"RSN: found matching PMKID from PMKSA cache");
EOF

# -------------------------------------------------------------- libraries

export CC=$target-gcc AR=$target-ar RANLIB=$target-ranlib STRIP=$target-strip
jobs=$(nproc)
# Small code, each function on its own so that the linker can leave out what is
# not used, and no trace of the folder it was built in.
flags="-Os -ffunction-sections -fdata-sections -fstack-protector-strong
       -D_FORTIFY_SOURCE=2 -ffile-prefix-map=$work=."
flags=$(echo $flags)
lib=$work/lib

# run LOGNAME COMMAND...    quiet unless it fails
run() {
    local log=$work/$1.log; shift
    "$@" >"$log" 2>&1 || { tail -40 "$log"; die "failed: $*"; }
}

say "libnl (talks to the kernel's Wi-Fi interface)"
cd "$work/nl"
run nl-configure ./configure --host=$target --prefix="$lib" --disable-shared \
    --enable-static --disable-cli --disable-pthreads CFLAGS="$flags"
run nl-make make -j"$jobs" lib/libnl-3.la lib/libnl-genl-3.la
mkdir -p "$lib/include"
cp lib/.libs/libnl-3.a lib/.libs/libnl-genl-3.a "$lib/"
cp -r include/netlink "$lib/include/"

say "OpenSSL, only the arithmetic part (libcrypto)"
cd "$work/openssl"
# Left in: AES, SHA, MD5, HMAC, CMAC, big numbers, elliptic curves (SAE), DH,
# RC4 (only for old WPA1 routers). Everything else is switched off.
off="apps argon2 aria async autoerrinit autoload-config bf blake2 camellia cast
     chacha cmp cms comp ct des dgram docs dsa dso dtls ec2m ecx engine err
     filenames gost http idea ktls makedepend mdc2 ml-dsa ml-kem module
     multiblock nextprotoneg ocb ocsp poly1305 psk quic rc2 rfc3779 rmd160
     scrypt seed shared siphash siv slh-dsa sm2 sm3 sm4 sock srp srtp ssl
     static-engine tests thread-pool threads tls ts ui-console whirlpool"
# The compile options are stored in the library as text, so none may hold $work.
run ssl-configure ./Configure linux-aarch64 --prefix=/usr --openssldir=/etc/ssl \
    $(printf ' no-%s' $off) \
    -Os -ffunction-sections -fdata-sections -fstack-protector-strong
run ssl-generated make -j"$jobs" build_generated
run ssl-make make -j"$jobs" libcrypto.a
cp libcrypto.a "$lib/"
cp -r include/openssl "$lib/include/"

# ---------------------------------------------------------------- programs

# make_wpa FOLDER PROGRAM...    builds with the .config read from standard input
make_wpa() {
    local dir=$1; shift
    cat >"$work/wpa/$dir/.config"
    run "$dir" make -C "$work/wpa/$dir" -j"$jobs" V=1 "$@" \
        CC=$CC LIBNL_INC="$lib/include" PKG_CONFIG=false \
        EXTRA_CFLAGS="$flags -I$lib/include" \
        LDFLAGS="-static -L$lib -Wl,--gc-sections -Wl,--build-id=none"
}

say "wpa_supplicant and wpa_cli"
make_wpa wpa_supplicant wpa_supplicant wpa_cli <<'EOF'
# Talk to the Wi-Fi driver through nl80211 and libnl 3
CONFIG_DRIVER_NL80211=y
CONFIG_LIBNL32=y
# Settings come from a file; control over a unix socket
CONFIG_BACKEND=file
CONFIG_CTRL_IFACE=y
# Our own Wi-Fi for the first set-up (mode=2)
CONFIG_AP=y
# WPA3. WPA2, its SHA256 form and protected management frames are always in 2.11
CONFIG_SAE=y
# ... and with its larger curves (groups 20 and 21), which are tried by default
NEED_SHA384=y
NEED_SHA512=y
NEED_HMAC_SHA384_KDF=y
NEED_HMAC_SHA512_KDF=y
# Elliptic curves for WPA3: the built-in crypto has none
CONFIG_TLS=openssl
# Random numbers from the kernel call, no /dev/random needed
CONFIG_GETRANDOM=y
# Our program writes the settings file, wpa_supplicant never does
CONFIG_NO_CONFIG_WRITE=y
EOF

say "hostapd and hostapd_cli"
make_wpa hostapd hostapd hostapd_cli <<'EOF'
CONFIG_DRIVER_NL80211=y
CONFIG_LIBNL32=y
CONFIG_CTRL_IFACE=y
CONFIG_SAE=y
NEED_SHA384=y
NEED_SHA512=y
NEED_HMAC_SHA384_KDF=y
NEED_HMAC_SHA512_KDF=y
CONFIG_TLS=openssl
CONFIG_GETRANDOM=y
CONFIG_IEEE80211AC=y
CONFIG_IEEE80211AX=y
CONFIG_NO_RADIUS=y
CONFIG_NO_ACCOUNTING=y
CONFIG_NO_VLAN=y
EOF

# ----------------------------------------------------------------- results

say "results in $out"
mkdir -p "$out/licenses"
for p in wpa_supplicant/wpa_supplicant wpa_supplicant/wpa_cli \
         hostapd/hostapd hostapd/hostapd_cli; do
    $STRIP -o "$out/${p##*/}" "$work/wpa/$p"
    file -b "$out/${p##*/}" | grep -q 'ARM aarch64.*statically linked' ||
        die "${p##*/} is not a static arm64 program"
    ! grep -qF "$work" "$out/${p##*/}" || die "${p##*/} contains the build folder"
done
cp "$work/wpa/README"           "$out/licenses/wpa-BSD.txt"      # COPYING only points here
cp "$work/openssl/LICENSE.txt"  "$out/licenses/openssl-Apache-2.0.txt"
cp "$work/nl/COPYING"           "$out/licenses/libnl-LGPL-2.1.txt"
cp /usr/share/doc/libc6-dev-arm64-cross/copyright "$out/licenses/glibc-LGPL-2.1.txt"
cd "$out"
sha256sum wpa_supplicant wpa_cli hostapd hostapd_cli | tee SHA256SUMS
ls -l wpa_supplicant wpa_cli hostapd hostapd_cli
if command -v qemu-aarch64-static >/dev/null; then
    for p in wpa_supplicant wpa_cli hostapd hostapd_cli; do
        # hostapd ends with status 1 after printing its version
        version=$(qemu-aarch64-static "./$p" -v 2>&1 || true)
        [[ $version == "$p v2.11"* ]] || die "$p does not run: $version"
        echo "${version%%$'\n'*}: runs"
    done
fi
