// The string: a WebSocket (RFC 6455) with just what a phone needs, and the pipes between the two loops.
//
// SPDX-License-Identifier: Apache-2.0
#include <string.h>
#include "pipe.h"

#include <stdio.h>
#include <stdlib.h>
#include <strings.h>

/* ---------- pipes ---------- */

// One loop puts and the other takes, so each number has only one who changes it.

static void copy_in(ahoy_pipe *p, unsigned at, const uint8_t *b, unsigned n) {
    for (unsigned i = 0; i < n; i++) p->b[(at + i) % sizeof p->b] = b[i];
}

static void copy_out(const ahoy_pipe *p, unsigned at, uint8_t *b, unsigned n) {
    for (unsigned i = 0; i < n; i++) b[i] = p->b[(at + i) % sizeof p->b];
}

bool ahoy_put(ahoy_pipe *p, uint8_t kind, const void *b, int n) {
    unsigned put = atomic_load(&p->put), got = atomic_load(&p->got);
    if (n < 0 || n > AHOY_MOST || put - got + 3 + (unsigned)n > sizeof p->b) return false;
    uint8_t head[3] = {kind, (uint8_t)(n >> 8), (uint8_t)n};
    copy_in(p, put, head, 3);
    copy_in(p, put + 3, b, (unsigned)n);
    atomic_store(&p->put, put + 3 + (unsigned)n); // only now the other side sees it
    return true;
}

// ahoy_take gives how long the next message is, or -1 when there is none.
int ahoy_take(ahoy_pipe *p, uint8_t *kind, void *to, int most) {
    unsigned got = atomic_load(&p->got), put = atomic_load(&p->put);
    if (put == got) return -1;
    uint8_t head[3];
    copy_out(p, got, head, 3);
    int n = head[1] << 8 | head[2];
    *kind = head[0];
    copy_out(p, got + 3, to, (unsigned)(n < most ? n : most));
    atomic_store(&p->got, got + 3 + (unsigned)n);
    return n < most ? n : most;
}

unsigned pipe_waits(ahoy_pipe *p) { return atomic_load(&p->put) - atomic_load(&p->got); }

void pipe_clear(ahoy_pipe *p) { atomic_store(&p->got, atomic_load(&p->put)); }

/* ---------- SHA-1 and base64, only for the handshake. It proves that a WebSocket answers and nothing else ---------- */

static uint32_t turn(uint32_t x, int n) { return x << n | x >> (32 - n); }

static void sha1(const char *s, uint8_t out[20]) { // up to 119 bytes
    uint8_t b[128] = {0};
    size_t n = strlen(s), all = n < 56 ? 64 : 128;
    memcpy(b, s, n);
    b[n] = 0x80;
    b[all - 2] = (uint8_t)(n * 8 >> 8);
    b[all - 1] = (uint8_t)(n * 8);
    uint32_t h[5] = {0x67452301, 0xEFCDAB89, 0x98BADCFE, 0x10325476, 0xC3D2E1F0};
    for (size_t at = 0; at < all; at += 64) {
        uint32_t w[80], v[5];
        for (int i = 0; i < 16; i++)
            w[i] = (uint32_t)b[at + 4 * i] << 24 | (uint32_t)b[at + 4 * i + 1] << 16 | (uint32_t)b[at + 4 * i + 2] << 8 | b[at + 4 * i + 3];
        for (int i = 16; i < 80; i++) w[i] = turn(w[i - 3] ^ w[i - 8] ^ w[i - 14] ^ w[i - 16], 1);
        memcpy(v, h, sizeof v);
        for (int i = 0; i < 80; i++) {
            uint32_t f = i < 20 ? ((v[1] & v[2]) | (~v[1] & v[3])) + 0x5A827999
                       : i < 40 ? (v[1] ^ v[2] ^ v[3]) + 0x6ED9EBA1
                       : i < 60 ? ((v[1] & v[2]) | (v[1] & v[3]) | (v[2] & v[3])) + 0x8F1BBCDC
                                : (v[1] ^ v[2] ^ v[3]) + 0xCA62C1D6;
            f += turn(v[0], 5) + v[4] + w[i];
            v[4] = v[3], v[3] = v[2], v[2] = turn(v[1], 30), v[1] = v[0], v[0] = f;
        }
        for (int i = 0; i < 5; i++) h[i] += v[i];
    }
    for (int i = 0; i < 20; i++) out[i] = (uint8_t)(h[i / 4] >> (24 - i % 4 * 8));
}

static void base64(const uint8_t *b, int n, char *to) {
    static const char abc[] = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    for (int i = 0; i < n; i += 3) {
        uint32_t x = (uint32_t)b[i] << 16 | (i + 1 < n ? (uint32_t)b[i + 1] << 8 : 0) | (i + 2 < n ? b[i + 2] : 0);
        *to++ = abc[x >> 18];
        *to++ = abc[x >> 12 & 63];
        *to++ = i + 1 < n ? abc[x >> 6 & 63] : '=';
        *to++ = i + 2 < n ? abc[x & 63] : '=';
    }
    *to = 0;
}

/* ---------- the WebSocket ---------- */

enum { MORE = 0, TEXT = 1, SOUND = 2, CLOSE = 8, PING = 9, PONG = 10 };

typedef struct {
    ahoy_phone *p;
    const ahoy_wire *w;
    uint8_t in[AHOY_MOST + 256];
    int have;
    uint8_t all[AHOY_MOST + 1]; // one message, which may come in parts
    int n, kind;
    uint32_t last; // when something came
    bool asked;
    bool greeted;  // our hello is on its way
    const char *why;
} sock;

// The answer is longer than a stack of a small chip likes, and there is only one string.
static sock one;
static char said[120];

static int send_frame(sock *s, int kind, const void *b, int n) {
    static uint8_t f[AHOY_MOST + 8];
    int at = 0;
    f[at++] = (uint8_t)(0x80 | kind);
    if (n < 126) {
        f[at++] = (uint8_t)(0x80 | n);
    } else {
        f[at++] = 0x80 | 126;
        f[at++] = (uint8_t)(n >> 8);
        f[at++] = (uint8_t)n;
    }
    uint8_t *mask = f + at;
    ahoy_random(mask, 4);
    at += 4;
    for (int i = 0; i < n; i++) f[at + i] = ((const uint8_t *)b)[i] ^ mask[i % 4];
    return s->w->write(s->w->with, f, at + n);
}

static const char *knock(sock *s, const char *host) {
    uint8_t chance[16], sum[20];
    char key[32], want[40], line[256];
    ahoy_random(chance, sizeof chance);
    base64(chance, sizeof chance, key);
    snprintf(line, sizeof line, "%s258EAFA5-E914-47DA-95CA-C5AB0DC85B11", key);
    sha1(line, sum);
    base64(sum, sizeof sum, want);
    int n = snprintf(line, sizeof line, "GET " AHOY_PATH " HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
                     "Sec-WebSocket-Version: 13\r\nSec-WebSocket-Key: %s\r\n\r\n", host, key);
    if (n >= (int)sizeof line) return "the address is too long";
    if (s->w->write(s->w->with, line, n)) return "it hung up at once";

    // The answer has a line for each thing. We need the first one, and one that begins with Sec-WebSocket-Accept.
    bool first = true, right = false;
    for (uint32_t since = ahoy_ms();;) {
        char *end = memchr(s->in, '\n', (size_t)s->have);
        if (end) {
            int len = (int)(end - (char *)s->in) + 1;
            char *l = (char *)s->in;
            *end = 0;
            if (end > l && end[-1] == '\r') end[-1] = 0;
            if (first && strncmp(l, "HTTP/1.1 101", 12)) {
                snprintf(said, sizeof said, "no Ahoy answers there, but \"%.40s\"", l);
                return said;
            }
            if (!strncasecmp(l, "Sec-WebSocket-Accept:", 21)) {
                l += 21;
                l += strspn(l, " \t");
                right = !strncmp(l, want, strlen(want));
            }
            bool done = !*(char *)s->in;
            first = false;
            s->have -= len;
            memmove(s->in, s->in + len, (size_t)s->have);
            if (done) return right ? NULL : "something else than Ahoy answers there";
            continue;
        }
        if (s->have == sizeof s->in) return "the answer is too long";
        n = s->w->read(s->w->with, s->in + s->have, (int)sizeof s->in - s->have, 100);
        if (n < 0) return "it hung up";
        s->have += n;
        if (ahoy_ms() - since > 10000) return "nobody answers";
    }
}

// message passes one on to the other loop.
static bool message(sock *s) {
    if (s->kind == SOUND) {
        for (int i = 0; i < s->n; i += AHOY_FRAME) // when there is no room it is late anyway
            ahoy_put(&s->p->in, 's', s->all + i, s->n - i < AHOY_FRAME ? s->n - i : AHOY_FRAME);
        return true;
    }
    char type[8] = "", state[8] = "", at[80] = "", near[80] = "";
    const char *json = (char *)s->all;
    s->all[s->n] = 0;
    ahoy_text(json, "type", type, sizeof type);
    if (!strcmp(type, "error")) {
        ahoy_text(json, "say", said, sizeof said);
        s->why = said;
        return false;
    }
    if (!strcmp(type, "is") && s->w->is) {
        ahoy_text(json, "state", state, sizeof state);
        ahoy_text(json, "at", at, sizeof at);
        ahoy_text(json, "near", near, sizeof near);
        s->w->is(s->w->with, state, at, near);
    }
    if (ahoy_put(&s->p->in, 't', json, s->n)) return true;
    s->why = "the phone is stuck";
    return false;
}

// frame takes one frame out of what came. 0 means that there is no whole one yet, and -1 that it's over.
static int frame(sock *s) {
    const uint8_t *b = s->in;
    if (s->have < 2) return 0;
    int op = b[0] & 15, n = b[1] & 127, at = 2;
    if (b[0] & 0x70 || b[1] & 0x80) return -1; // nothing we have agreed on
    if (n == 126) {
        if (s->have < 4) return 0;
        n = b[2] << 8 | b[3];
        at = 4;
    }
    if (n > AHOY_MOST || (b[1] & 127) == 127) {
        s->why = "that message was too long";
        return -1;
    }
    if (s->have < at + n) return 0;
    switch (op) {
    case PING:
        if (n > 125 || send_frame(s, PONG, b + at, n)) return -1;
        break;
    case PONG:
        break;
    case CLOSE:
        send_frame(s, CLOSE, b + at, n < 2 ? 0 : 2);
        return -1;
    case TEXT: case SOUND: case MORE:
        if (op != MORE) s->kind = op, s->n = 0;
        if (!s->kind || s->n + n > AHOY_MOST) return -1;
        memcpy(s->all + s->n, b + at, (size_t)n);
        s->n += n;
        if (b[0] & 0x80) {
            if (!message(s)) return -1;
            s->kind = 0;
        }
        break;
    default:
        return -1;
    }
    s->have -= at + n;
    memmove(s->in, s->in + at + n, (size_t)s->have);
    return 1;
}

// tell sends what the other loop has to say.
static bool tell(sock *s) {
    static uint8_t b[AHOY_MOST];
    uint8_t kind;
    // After a hole the oldest sound would be late, so it goes. Words stay.
    bool late = pipe_waits(&s->p->out) > 10 * (AHOY_FRAME + 3);
    for (int n; (n = ahoy_take(&s->p->out, &kind, b, sizeof b)) >= 0;) {
        if (kind == 'h') s->greeted = true;
        if (!s->greeted) continue; // from before this connection
        if (kind == 's') {
            if (late && pipe_waits(&s->p->out) > 4 * (AHOY_FRAME + 3)) continue;
            if (send_frame(s, SOUND, b, n)) return false;
        } else if (send_frame(s, TEXT, b, n)) {
            return false;
        }
    }
    return true;
}

const char *ahoy_string(ahoy_phone *p, const ahoy_wire *w, const char *host) {
    static unsigned count;
    sock *s = &one;
    memset(s, 0, sizeof *s);
    s->p = p;
    s->w = w;
    const char *why = knock(s, host);
    if (why) return why;
    s->last = ahoy_ms();
    pipe_clear(&p->out); // what is left from the last connection
    atomic_store(&p->on, ++count ? count : ++count); // now the other loop says hello
    for (;;) {
        int got = 1, n;
        while (got > 0) got = frame(s);
        if (got < 0) break;
        bool busy = atomic_load(&p->busy);
        n = w->read(w->with, s->in + s->have, (int)sizeof s->in - s->have, busy ? 5 : 20);
        if (n < 0) break;
        uint32_t now = ahoy_ms(), quiet = now - s->last;
        if (n > 0) {
            s->have += n;
            s->last = now;
            s->asked = false;
        } else if (quiet > (busy ? 5000u : 20000u)) {
            s->why = "Ahoy has gone silent";
            break;
        } else if (!s->asked && quiet > (busy ? 2000u : 10000u)) {
            s->asked = true;
            if (send_frame(s, PING, "", 0)) break;
        }
        if (!tell(s)) break;
    }
    atomic_store(&p->on, 0);
    return s->why ? s->why : "the connection ended";
}

/* ---------- ways ---------- */

// part reads an address such as https://ahoy.example.org or 192.168.1.20:8080.
static bool part(const char *s, ahoy_way *to) {
    memset(to, 0, sizeof *to);
    to->tls = true;
    s += strspn(s, " ");
    if (!strncasecmp(s, "https://", 8)) {
        s += 8;
    } else if (!strncasecmp(s, "http://", 7)) {
        s += 7;
        to->tls = false;
    } else { // somebody typed it. At home there is no certificate
        size_t n = strcspn(s, "/ ");
        const char *port = memchr(s, ':', n);
        size_t host = port ? (size_t)(port - s) : n;
        bool numbers = strspn(s, "0123456789.") >= host, local = host > 6 && !strncasecmp(s + host - 6, ".local", 6);
        to->tls = !numbers && !local && memchr(s, '.', host);
    }
    size_t n = strcspn(s, ":/ ");
    if (n == 0 || n >= sizeof to->host) return false;
    memcpy(to->host, s, n);
    to->port = s[n] == ':' ? atoi(s + n + 1) : to->tls ? 443 : 80;
    memcpy(to->name, to->host, n);
    return to->port > 0 && to->port < 65536;
}

bool ahoy_find(const char *at, const char *near, const char *typed, int n, ahoy_way *to) {
    ahoy_way far, close;
    bool known = part(at, &far);
    if (known && far.tls && part(near, &close) && n-- == 0) {
        *to = far;
        memcpy(to->host, close.host, sizeof to->host);
        to->port = strchr(near, ':') ? close.port : 443;
        return true;
    }
    if (known && n-- == 0) {
        *to = far;
        return true;
    }
    if (known && far.tls) return false;
    if (*typed) return part(typed, to) && n == 0;
    return part("http://ahoy.local", to) && n == 0;
}
