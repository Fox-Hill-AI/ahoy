#!/bin/sh
# Tries out a program with a pretend adapter on a pretend home network (Linux, as root).
# Usage: internal/ata/play.sh [shy] PROGRAM [ARGUMENTS]
# Run it from an empty folder: the program keeps its files there. It runs at
# 192.168.77.20/24, and the adapter comes ten seconds later. A shy one never asks around: type its
# password, abc12DEF. The end says if the phone worked.
set -eu
exec 3<&0 # a program in the background gets no keyboard otherwise
here=$(cd "$(dirname "$0")" && pwd)
shy=
if [ "$1" = shy ]; then shy=1; shift; fi
work=$(mktemp -d)
home=ahoy-home-$$ away=ahoy-adapter-$$
end() {
	[ -z "${pid:-}" ] || kill "$pid" 2>/dev/null || :
	ip netns del $home 2>/dev/null || :
	ip netns del $away 2>/dev/null || :
	rm -rf "$work"
}
trap end EXIT
trap 'exit 1' INT TERM
(cd "$here" && go test -c -o "$work/adapter" .)
ip netns add $home
ip netns add $away
ip -n $home link add eth0 type veth peer name eth0 netns $away
ip -n $away link set eth0 address c0:74:ad:01:02:03
for n in $home $away; do ip -n $n link set lo up; ip -n $n link set eth0 up; done
ip -n $home addr add 192.168.77.20/24 dev eth0
ip -n $away addr add 192.168.77.44/24 dev eth0
ip -n $home route add default via 192.168.77.1 # the router, which never answers
ip -n $away route add 224.0.0.0/4 dev eth0
ip netns exec $home "$@" <&3 &
pid=$!
sleep "${AHOY_WAIT:-10}" # a whole box in an emulator needs longer
AHOY_ADAPTER=192.168.77.44 AHOY_SHY=$shy ip netns exec $away "$work/adapter" -test.run PlayAdapter -test.v
