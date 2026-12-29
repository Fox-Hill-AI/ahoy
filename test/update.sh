#!/bin/sh
# Brings newer programs to an installed Ahoy box and looks at what systemd does with them. Only for a computer that nobody
# needs: it changes the settings, and it stops the box. The rest of the way, from the Helm on, is tested in cmd/ahoy.
# Usage: sudo test/update.sh start PROGRAM   two broken ones, then PROGRAM, which stays on trial
#        sudo test/update.sh end             a few minutes later: it runs well and stays
set -eu
home=/var/lib/ahoy kept=/var/lib/ahoy-keeper link=/run/ahoy-keeper/ahoy
stop() { echo "test/update.sh: $*" >&2; journalctl -u ahoy-box -u ahoy-keeper --no-pager | tail -40 >&2; exit 1; }
is() { [ "$1" = "$2" ] || stop "$3: $1 instead of $2"; }
# What the box itself does with a test build that has come from the Helm.
send() {
	rm -rf "$home/update"
	install -d -m 700 -o ahoy -g ahoy "$home/update"
	install -m 600 -o ahoy -g ahoy "$1" "$home/update/program"
	sha256sum "$1" | cut -d ' ' -f 1 > "$home/update/test"
	sum=$(cut -c 1-12 "$home/update/test")
	systemctl restart ahoy-box || true # one that ends right away may not even count as started
}
page() { curl -fsSL --retry 20 --retry-connrefused --retry-delay 1 -o /dev/null http://localhost/; }
runs() { # what the service runs, not what the link says
	p=$(systemctl show ahoy-box -p MainPID --value)
	readlink "/proc/$p/exe"
}
if [ "$1" = end ]; then
	n=0
	until journalctl -u ahoy-keeper --no-pager | grep -q 'runs well and stays'; do
		n=$((n + 1))
		[ $n -lt 80 ] || stop "the trial doesn't end"
		sleep 5
	done
	new=$(readlink $link)
	systemctl restart ahoy-box
	page
	is "$(readlink $link)" "$new" "after the trial"
	# ExecStartPost starts the keeper asynchronously on every restart. Even
	# with no trial left, it can still be checking when the page first opens.
	n=0
	until [ "$(systemctl show ahoy-keeper -p ActiveState --value)" = inactive ]; do
		n=$((n + 1))
		[ "$n" -lt 15 ] || stop "the keeper still watches"
		sleep 1
	done
	is "$(systemctl show ahoy-keeper -p Result --value)" success "the keeper after the trial"
	systemctl stop ahoy-box
	exit
fi

card=$(readlink -f "$(systemctl cat ahoy-box | sed -n 's/^ExecStartPre=+\([^ ]*\).*/\1/p')")
systemctl restart ahoy-box
page
is "$(runs)" "$card" "nothing new is here"

# Without the setting nobody can send a program.
send "$2"
page
is "$(runs)" "$card" "not allowed"
[ ! -e "$home/update" ] || stop "what came is still there"

printf '\nAHOY_TEST_BUILDS=true\nAHOY_PATIENCE=15s\n' >> /etc/ahoy/box.conf
for how in 'exit 1' 'exec sleep 1000'; do # one ends, and one runs on and never answers
	broken=$(mktemp)
	printf '#!/bin/sh\necho spoiled > %s/ahoy.db\n%s\n' "$home" "$how" > "$broken"
	send "$broken"
	rm "$broken"
	n=0
	until [ "$(readlink $link)" = "$card" ]; do
		n=$((n + 1))
		[ $n -lt 40 ] || stop "it doesn't go back after $how"
		sleep 1
	done
	page
	is "$(runs)" "$card" "after $how"
	[ "$(head -c 6 "$home/ahoy.db")" = SQLite ] || stop "the family's data are spoiled"
	is "$(stat -c %U "$home/ahoy.db")" ahoy "the family's data belong to"
done
sed -i '/^AHOY_PATIENCE/d' /etc/ahoy/box.conf

send "$2"
page
is "$(runs)" "$kept/ahoy-test-$sum" "the new one"
is "$(systemctl show ahoy-box -p User --value)" ahoy "the user"
is "$(ps -o user= -p "$(systemctl show ahoy-box -p MainPID --value)")" ahoy "the user of the new one"
systemctl is-active -q ahoy-keeper || stop "nobody watches the new one"
is "$(stat -c '%U %a' "$kept/ahoy-test-$sum")" "root 755" "the new program belongs to"
echo "$kept/ahoy-test-$sum is on trial"
