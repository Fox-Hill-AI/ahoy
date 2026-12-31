// An Ahoy phone on any Linux computer, with the same program as the kit. It is also the shortest example of how to use
// ../core: bring a clock, some chance, a connection and 20 ms of sound at a time.
//
//   make
//   ./phone                    looks for http://ahoy.local
//   ./phone 192.168.1.20       the address of the box
//
// Then type: u and Enter lifts the handset, d puts it down, and numbers are keys. It uses arecord and aplay (package
// alsa-utils) for the sound. Wear headphones, or the other side hears itself.
//
// It has no TLS, so it is for the network at home. ../python does TLS and works from anywhere.
//
// SPDX-License-Identifier: Apache-2.0
#include "ahoy.h"
#include "pretend.h"

#include <errno.h>
#include <netdb.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/random.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

static ahoy_phone phone;
static const char *typed = "";

uint32_t ahoy_ms(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (uint32_t)((uint64_t)t.tv_sec * 1000 + (uint64_t)t.tv_nsec / 1000000);
}

void ahoy_random(void *to, size_t n) {
    if (getrandom(to, n, 0) != (ssize_t)n) abort();
}

/* ---------- the string ---------- */

static int take(void *with, void *to, int most, int ms) {
    struct pollfd p = {.fd = *(int *)with, .events = POLLIN};
    int n = poll(&p, 1, ms);
    if (n <= 0) return n < 0 && errno != EINTR ? -1 : 0;
    n = (int)recv(p.fd, to, (size_t)most, 0);
    return n > 0 ? n : -1;
}

static int give(void *with, const void *from, int n) {
    for (int sent = 0, m; sent < n; sent += m)
        if ((m = (int)send(*(int *)with, (const char *)from + sent, (size_t)(n - sent), MSG_NOSIGNAL)) <= 0) return -1;
    return 0;
}

static int reach(const char *host, int port) {
    char number[8];
    struct addrinfo want = {.ai_socktype = SOCK_STREAM}, *all, *a;
    snprintf(number, sizeof number, "%d", port);
    if (getaddrinfo(host, number, &want, &all)) return -1;
    int s = -1;
    for (a = all; a; a = a->ai_next) {
        struct timeval most = {.tv_sec = 10};
        int now = 1;
        if ((s = socket(a->ai_family, a->ai_socktype, a->ai_protocol)) < 0) continue;
        setsockopt(s, SOL_SOCKET, SO_SNDTIMEO, &most, sizeof most);
        setsockopt(s, IPPROTO_TCP, TCP_NODELAY, &now, sizeof now); // sound can't wait for company
        if (!connect(s, a->ai_addr, a->ai_addrlen)) break;
        close(s);
        s = -1;
    }
    freeaddrinfo(all);
    return s;
}

static void *string(void *arg) {
    for (;; sleep(1)) {
        ahoy_way way;
        if (!ahoy_find("", "", typed, 0, &way) || way.tls) {
            fprintf(stderr, "This phone needs an address at home, such as 192.168.1.20\n");
            exit(1);
        }
        int s = reach(way.host, way.port);
        if (s < 0) {
            fprintf(stderr, "nobody answers at %s\n", way.host);
            continue;
        }
        ahoy_wire wire = {.with = &s, .read = take, .write = give};
        fprintf(stderr, "%s\n", ahoy_string(&phone, &wire, way.name));
        close(s);
    }
    return arg;
}

/* ---------- hands ---------- */

static void *hands(void *arg) {
    char b[80], keys[90];
    while (fgets(b, sizeof b, stdin)) {
        if (!strcmp(b, "u\n")) pretend_do("up");
        else if (!strcmp(b, "d\n")) pretend_do("down");
        else if (strchr(AHOY_KEYS, *b)) snprintf(keys, sizeof keys, "keys %s", b), pretend_do(keys);
        else pretend_do(b);
    }
    exit(0);
    return arg;
}

/* ---------- the phone ---------- */

// remember gives the secret of this phone, which is what makes it the same phone tomorrow.
static void remember(char secret[33]) {
    char at[512];
    const char *kept = getenv("AHOY_PHONE"), *home = getenv("HOME");
    snprintf(at, sizeof at, "%s%s", kept ? kept : home ? home : ".", kept ? "" : "/.ahoy-phone");
    FILE *f = fopen(at, "r");
    if (f && fscanf(f, "%32s", secret) == 1 && strlen(secret) == 32) {
        fclose(f);
        return;
    }
    ahoy_secret(secret);
    umask(077); // nobody else may read it
    if (!(f = fopen(at, "w")) || fprintf(f, "%s\n", secret) < 0 || fclose(f)) perror(at), exit(1);
}

int main(int n, char **arg) {
    bool pretend = n > 1 && !strncmp(arg[1], "-pretend", 8), speaker = pretend && !strcmp(arg[1], "-pretend-speaker");
    if (n > 1 + pretend) typed = arg[1 + pretend];
    char secret[33];
    signal(SIGPIPE, SIG_IGN);
    remember(secret);
    ahoy_start(&phone, secret, "Linux phone", "ahoy-linux", speaker, true);

    FILE *mic = NULL, *ear = NULL;
    if (!pretend) {
        const char *form = "-q -t raw -f S16_LE -r 8000 -c 1 --buffer-time=80000";
        char in[120], out[120];
        snprintf(in, sizeof in, "arecord %s", form);
        snprintf(out, sizeof out, "aplay %s", form);
        if (!(mic = popen(in, "r")) || !(ear = popen(out, "w"))) perror("sound"), exit(1);
    }
    pthread_t t;
    pthread_create(&t, NULL, string, NULL);
    pthread_create(&t, NULL, hands, NULL);

    struct timespec next;
    clock_gettime(CLOCK_MONOTONIC, &next);
    for (;;) {
        ahoy_hands h = {0};
        int16_t in[AHOY_FRAME], out[AHOY_FRAME], bell[AHOY_FRAME];
        if (pretend) { // the clock says when 20 ms are over. Otherwise the microphone does
            next.tv_nsec += 20000000;
            if (next.tv_nsec >= 1000000000) next.tv_nsec -= 1000000000, next.tv_sec++;
            clock_nanosleep(CLOCK_MONOTONIC, TIMER_ABSTIME, &next, NULL);
            pretend_mic(in);
        } else if (fread(in, sizeof in, 1, mic) != 1) {
            fprintf(stderr, "no microphone\n");
            return 1;
        }
        pretend_hands(&h);
        ahoy_tick(&phone, &h, in, out, bell);
        pretend_look(&phone, out, bell);
        for (int i = 0; ear && i < AHOY_FRAME; i++) out[i] = (int16_t)(out[i] | bell[i]); // never both
        if (ear && (fwrite(out, sizeof out, 1, ear) != 1 || fflush(ear))) return 1;
    }
}
