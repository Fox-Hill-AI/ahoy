#!/bin/sh
# Puts the try-out page together in OUT: the real app three times, and a pretend server around it.
# Any web server that serves files can show it. Usage: demo/build.sh OUT
set -eu
cd "$(dirname "$0")/.."
mkdir -p "$1"
out=$(cd "$1" && pwd)
cp -R web/app/css web/app/fonts web/app/img web/app/js "$out/"
cp demo/index.html demo/harbor.js demo/phone.js brand/logo/lockup.svg "$out/"
# The phone's page is the app's own, with the stand-ins loaded first and, as on a real phone, no scrollbars.
sed -e 's|<link rel="manifest".*||' \
	-e 's|<script type="module" src="js/main.js"></script>|<style>*{scrollbar-width:none}</style>\n<script src="phone.js"></script>\n<script type="module">import { unlock } from "./js/sound.js"; unlock();</script>\n&|' \
	web/app/index.html > "$out/phone.html"
grep -q 'src="phone.js"' "$out/phone.html"
# Calls go to the stand-in by its own name: some viewers take RTCPeerConnection away for good.
sed 's|new RTCPeerConnection(|new PretendPeer(|' web/app/js/call.js > "$out/js/call.js"
grep -q 'new PretendPeer(' "$out/js/call.js"
# In a silent preview there is no AudioContext to unlock.
sed 's/let isOn = false/let isOn = !(window.AudioContext || window.webkitAudioContext)/' web/app/js/main.js > "$out/js/main.js"
grep -q 'let isOn = !' "$out/js/main.js"
