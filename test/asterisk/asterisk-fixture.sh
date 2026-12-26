#!/usr/bin/env bash
# Reusable throw-away Asterisk for Ahoy's automated tests. Needs only the
# Debian/Ubuntu package "asterisk" (20.x) and openssl. Runs as the calling user,
# never touches /etc/asterisk, /var/lib/asterisk or a system Asterisk.
#
#   asterisk-fixture.sh start    # prints KEY=VALUE lines (eval-able), returns when ready
#   asterisk-fixture.sh stop     # clean stop, removes the run directory
#   asterisk-fixture.sh cli "pjsip show contacts"
#   asterisk-fixture.sh ring 101 600   # PBX calls endpoint 101 and connects it to exten 600
#   asterisk-fixture.sh from aunt 101 600    # the same, from +1 505 555 0142; or from "stranger"
#   asterisk-fixture.sh log
#
# Environment (defaults):
#   AHOY_AST_RUN=/tmp/ahoy-ast      run dir. KEEP IT SHORT: the control socket path
#                                   ($RUN/asterisk.ctl) is a unix socket, 107 bytes max.
#   AHOY_AST_BIND=127.0.0.1
#   AHOY_AST_SIP_PORT=25060  AHOY_AST_TLS_PORT=25061
#   AHOY_AST_RTP_START=26000 AHOY_AST_RTP_END=26199
#   AHOY_AST_KEEP=1                 keep the run dir (logs) on stop
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RUN="${AHOY_AST_RUN:-/tmp/ahoy-ast}"
BIND="${AHOY_AST_BIND:-127.0.0.1}"
SIP_PORT="${AHOY_AST_SIP_PORT:-25060}"
TLS_PORT="${AHOY_AST_TLS_PORT:-25061}"
RTP_START="${AHOY_AST_RTP_START:-26000}"
RTP_END="${AHOY_AST_RTP_END:-26199}"
AST="$(command -v asterisk || echo /usr/sbin/asterisk)"
CONF="$RUN/etc/asterisk.conf"

pid() { [ -s "$RUN/asterisk.pid" ] && cat "$RUN/asterisk.pid" || true; }
# "ours" = the pid exists AND was started with our config file (guards against pid reuse)
alive() { local p; p="$(pid)"; [ -n "$p" ] && tr '\0' ' ' <"/proc/$p/cmdline" 2>/dev/null | grep -qF -- "$CONF"; }
cli() { "$AST" -C "$CONF" -rx "$1"; }

render() { sed -e "s|@RUN@|$RUN|g" -e "s|@BIND@|$BIND|g" -e "s|@SIP_PORT@|$SIP_PORT|g" \
  -e "s|@TLS_PORT@|$TLS_PORT|g" -e "s|@RTP_START@|$RTP_START|g" -e "s|@RTP_END@|$RTP_END|g" \
  -e "s|@MODDIR@|$MODDIR|g" -e "s|@DATADIR@|$DATADIR|g" "$1"; }

start() {
  if alive; then kill -CONT "$(pid)"   # a test that freezes it may have been stopped halfway
    echo "already running (pid $(pid))" >&2; info; return 0; fi
  [ -x "$AST" ] || { echo "asterisk not installed: apt-get install -y asterisk" >&2; exit 3; }
  [ "${#RUN}" -le 90 ] || { echo "AHOY_AST_RUN too long for a unix socket" >&2; exit 3; }
  local d; MODDIR=""
  for d in /usr/lib/*/asterisk/modules /usr/lib/asterisk/modules; do [ -d "$d" ] && { MODDIR="$d"; break; }; done
  DATADIR=/usr/share/asterisk   # must hold documentation/core-en_US.xml or res_pjsip refuses to load
  rm -rf "$RUN"; mkdir -p "$RUN"/{etc,lib,log,spool}; chmod 700 "$RUN"
  for f in asterisk pjsip rtp; do render "$HERE/conf/$f.conf.in" >"$RUN/etc/$f.conf"; done
  cp "$HERE"/conf/{modules,logger,extensions}.conf "$RUN/etc/"
  head -c 160 /dev/zero | tr '\0' '\377' >"$RUN/spool/blank.ulaw"
  # empty files silence "unable to load config" noise so any ERROR in the log is a real one
  for f in udptl acl features cel cdr pjproject ccss; do printf '[general]\n' >"$RUN/etc/$f.conf"; done
  printf '[general]\ncountry=us\n[us]\ndescription=US\nringcadence=2000,4000\ndial=350+440\nbusy=480+620/500,0/500\nring=440+480/2000,0/4000\ncongestion=480+620/250,0/250\n' >"$RUN/etc/indications.conf"
  openssl req -x509 -newkey rsa:2048 -nodes -days 30 -subj "/CN=localhost" \
    -addext "subjectAltName=DNS:localhost,IP:127.0.0.1" \
    -keyout "$RUN/etc/key.pem" -out "$RUN/etc/cert.pem" >/dev/null 2>&1
  # -f: stay in the foreground so $! is the real pid; setsid: survive the caller's Ctrl-C
  setsid "$AST" -f -C "$CONF" >"$RUN/log/stdout" 2>&1 </dev/null &
  local p=$!; echo "$p" >"$RUN/asterisk.pid"
  local i
  for i in $(seq 1 150); do   # 15 s
    # not alive(): until setsid has become Asterisk, the command line is another one
    kill -0 "$p" 2>/dev/null || { echo "asterisk died during start:" >&2; tail -n 30 "$RUN/log/stdout" "$RUN/log/messages" >&2; exit 1; }
    # ready = control socket answers and fully booted. A busy port does not stop Asterisk and
    # "pjsip show transports" still lists the transport, so look for the bind error itself.
    if [ -S "$RUN/asterisk.ctl" ] && cli "core waitfullybooted" 2>/dev/null | grep -q "fully booted"; then
      if grep -qE "Transport '[a-z]+' could not be started" "$RUN/log/messages"; then
        echo "port in use:" >&2; grep "could not be started" "$RUN/log/messages" >&2; stop; exit 1
      fi
      info; return 0
    fi
    sleep 0.1
  done
  echo "asterisk not ready after 15 s" >&2; tail -n 30 "$RUN/log/messages" >&2; stop; exit 1
}
info() { cat <<I
AHOY_AST_RUN=$RUN
AHOY_AST_PID=$(pid)
AHOY_AST_SIP=$BIND:$SIP_PORT
AHOY_AST_TLS=$BIND:$TLS_PORT
AHOY_AST_CA=$RUN/etc/cert.pem
I
}
stop() {
  local p; p="$(pid)"
  if alive; then
    cli "core stop now" >/dev/null 2>&1 || true
    for _ in $(seq 1 50); do alive || break; sleep 0.1; done
    if alive; then kill -TERM "$p" 2>/dev/null || true; sleep 1; fi
    if alive; then kill -KILL "$p" 2>/dev/null || true; fi
  fi
  [ "${AHOY_AST_KEEP:-}" = 1 ] || rm -rf "$RUN"
}
case "${1:-}" in
  start) start ;;
  stop) stop ;;
  status) alive && info ;;
  cli) cli "$2" ;;
  ring) cli "channel originate PJSIP/$2 extension $3@ahoy" ;;
  from) cli "channel originate Local/$3@$2 extension $4@ahoy" ;;
  log) cat "$RUN/log/messages" ;;
  *) sed -n '2,24p' "${BASH_SOURCE[0]}"; exit 2 ;;
esac
