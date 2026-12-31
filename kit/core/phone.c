// What a phone does with hands, sound and the words from Ahoy. All of it happens in one loop, once every 20 ms.
//
// SPDX-License-Identifier: Apache-2.0
#include "ahoy.h"
#include "pipe.h"
#include "sound.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

/* ---------- JSON, as much as the string needs ---------- */

static const char *blank(const char *s) { return s + strspn(s, " \t\r\n"); }

// after gives what comes after a text that begins at s, or NULL.
static const char *after(const char *s) {
    if (*s++ != '"') return NULL;
    for (; *s && *s != '"'; s++)
        if (*s == '\\' && !*++s) return NULL;
    return *s ? s + 1 : NULL;
}

// past gives what comes after a value.
static const char *past(const char *s) {
    if (*s == '"') return after(s);
    int deep = 0;
    for (; *s; s++) {
        if (*s == '"') {
            if (!(s = after(s))) return NULL;
            s--;
        } else if (*s == '{' || *s == '[') {
            deep++;
        } else if (*s == '}' || *s == ']') {
            if (deep-- == 0) return s;
        } else if (*s == ',' && deep == 0) {
            return s;
        }
    }
    return NULL;
}

// find gives the value with this name.
static const char *find(const char *s, const char *name) {
    size_t n = strlen(name);
    s = blank(s);
    if (*s != '{') return NULL;
    do {
        const char *key = blank(s + 1), *end = after(key);
        if (!end) return NULL;
        s = blank(end);
        if (*s != ':') return NULL;
        s = blank(s + 1);
        if ((size_t)(end - key) == n + 2 && !memcmp(key + 1, name, n)) return s;
        if (!(s = past(s))) return NULL;
        s = blank(s);
    } while (*s == ',');
    return NULL;
}

static int hex4(const char *s) {
    int v = 0;
    for (int i = 0; i < 4; i++) {
        const char *abc = "0123456789abcdef", *d = s[i] ? strchr(abc, s[i] >= 'A' && s[i] <= 'F' ? s[i] + 32 : s[i]) : NULL;
        if (!d) return -1;
        v = v << 4 | (int)(d - abc);
    }
    return v;
}

bool ahoy_text(const char *json, const char *name, char *to, size_t size) {
    const char *s = find(json, name);
    size_t n = 0;
    if (!size) return false;
    *to = 0;
    if (!s || *s != '"') return false;
    for (s++; *s && *s != '"';) {
        uint8_t c[4];
        size_t len = 1;
        if (*s != '\\') {
            c[0] = (uint8_t)*s++;
            while ((*s & 0xC0) == 0x80 && len < 4) c[len++] = (uint8_t)*s++; // the rest of the same letter
        } else if (s[1] != 'u') {
            const char *from = "bfnrt", *at = s[1] ? strchr(from, s[1]) : NULL;
            if (!s[1]) break;
            c[0] = at ? (uint8_t)"\b\f\n\r\t"[at - from] : (uint8_t)s[1];
            s += 2;
        } else {
            int v = hex4(s + 2), low;
            if (v < 0) break;
            s += 6;
            if (v >= 0xD800 && v < 0xDC00 && s[0] == '\\' && s[1] == 'u' && (low = hex4(s + 2)) >= 0xDC00 && low < 0xE000) {
                v = 0x10000 + ((v - 0xD800) << 10) + (low - 0xDC00);
                s += 6;
            }
            if (v < 0x80) {
                c[0] = (uint8_t)v;
            } else if (v < 0x800) {
                c[0] = (uint8_t)(0xC0 | v >> 6), c[1] = (uint8_t)(0x80 | (v & 63)), len = 2;
            } else if (v < 0x10000) {
                c[0] = (uint8_t)(0xE0 | v >> 12), c[1] = (uint8_t)(0x80 | (v >> 6 & 63)), c[2] = (uint8_t)(0x80 | (v & 63)), len = 3;
            } else {
                c[0] = (uint8_t)(0xF0 | v >> 18), c[1] = (uint8_t)(0x80 | (v >> 12 & 63)), c[2] = (uint8_t)(0x80 | (v >> 6 & 63)), c[3] = (uint8_t)(0x80 | (v & 63)), len = 4;
            }
        }
        if (n + len >= size) break; // as many whole letters as fit
        memcpy(to + n, c, len);
        n += len;
    }
    to[n] = 0;
    return true;
}

int ahoy_number(const char *json, const char *name, int other) {
    const char *s = find(json, name);
    return s && (*s == '-' || (*s >= '0' && *s <= '9')) ? atoi(s) : other;
}

// quote writes a text the way JSON wants it.
static void quote(char *to, size_t size, const char *s) {
    size_t n = 0;
    for (; *s && n + 3 < size; s++) {
        if ((uint8_t)*s < ' ') continue;
        if (*s == '"' || *s == '\\') to[n++] = '\\';
        to[n++] = *s;
    }
    to[n] = 0;
}

/* ---------- what it says ---------- */

static void say(ahoy_phone *p, const char *json) {
    if (p->was) ahoy_put(&p->out, 't', json, (int)strlen(json));
}

static void hello(ahoy_phone *p) {
    char b[256], name[2 * sizeof p->name], app[2 * sizeof p->app];
    quote(name, sizeof name, p->name);
    quote(app, sizeof app, p->app);
    int n = snprintf(b, sizeof b, "{\"type\":\"hello\",\"secret\":\"%s\",\"name\":\"%s\",\"kind\":\"%s\",\"keys\":%s,\"up\":%s,\"app\":\"%s\"}",
                     p->secret, name, p->speaker ? "speaker" : "handset", p->keys ? "true" : "false", p->up && !p->gone ? "true" : "false", app);
    if (n < (int)sizeof b) ahoy_put(&p->out, 'h', b, n);
}

static void lift(ahoy_phone *p) {
    if (p->up) return;
    p->up = true;
    p->gone = p->ringing = false;
    p->first = 0;
    p->tone_at = p->no_way = 0;
    p->heard = (ahoy_steady){0};
    say(p, "{\"type\":\"lift\"}");
}

static void hang(ahoy_phone *p) {
    if (!p->up) return;
    p->up = p->gone = false;
    p->note = p->first = 0;
    say(p, "{\"type\":\"hang\"}");
}

static void dial(ahoy_phone *p, char k) {
    char b[32];
    snprintf(b, sizeof b, "{\"type\":\"key\",\"key\":\"%c\"}", k);
    say(p, b);
    p->note = k;
    p->note_at = 0;
}

/* ---------- what Ahoy says ---------- */

static void told(ahoy_phone *p, const char *json) {
    char type[8], state[8];
    ahoy_text(json, "type", type, sizeof type);
    if (!strcmp(type, "is")) {
        ahoy_text(json, "state", state, sizeof state);
        p->no_way = 0; // Ahoy has taken this phone
        p->state = !strcmp(state, "ready") ? AHOY_READY : !strcmp(state, "new") ? AHOY_NEW : AHOY_WAIT;
    } else if (!strcmp(type, "ring") && !p->up) {
        ahoy_text(json, "name", p->caller, sizeof p->caller);
        p->pattern = ahoy_number(json, "pattern", 1);
        if (!p->ringing) p->bell_at = 0;
        p->ringing = true;
    } else if (!strcmp(type, "quiet")) {
        if (p->ringing) p->rang = ahoy_ms();
        p->ringing = false;
    } else if (!strcmp(type, "hang") && p->up) {
        if (p->speaker) {
            p->up = false;
        } else {
            p->gone = true; // quiet, until somebody puts the handset down
        }
        p->heard = (ahoy_steady){0};
    }
}

static void listen(ahoy_phone *p) {
    static uint8_t b[AHOY_MOST + 1];
    uint8_t kind;
    unsigned on = atomic_load(&p->on);
    if (on != p->was) { // another connection, or none
        pipe_clear(&p->in);
        p->was = on;
        p->alone = ahoy_ms();
        p->state = on ? AHOY_WAIT : AHOY_ALONE;
        p->ringing = false; // Ahoy says it again
        if (on) hello(p);
    }
    for (int n; (n = ahoy_take(&p->in, &kind, b, AHOY_MOST)) >= 0;) {
        if (kind == 's') {
            if (p->up && !p->gone) ahoy_steady_put(&p->heard, b, n);
        } else {
            b[n] = 0;
            told(p, (char *)b);
        }
    }
}

/* ---------- hands ---------- */

// Contacts bounce for a few milliseconds. We look only every 20 ms, so a key that was up twice in a row was really let go.

enum { ALONE = 15 * 50 }; // ticks of beeping, 15 seconds
enum { FIRST = 700, HELP = 3000, CALM = 1500 }; // milliseconds

// key is a key that went down.
static void key(ahoy_phone *p, char k) {
    if (!p->speaker) {
        if (p->up && !p->gone) dial(p, k);
        return;
    }
    // Without a handset any key picks up. While it rings, or just after, somebody may only have wanted to answer. So that
    // key is kept, and counts only when the next one shows that it was the beginning of a number, above all one for help.
    uint32_t now = ahoy_ms();
    bool rings = p->ringing;
    if (!p->up) {
        lift(p);
        if (rings || (k >= '1' && k <= '9' && p->rang && now - p->rang < CALM)) {
            p->first = k;
            p->answered = rings;
            p->first_ms = now;
            return;
        }
    } else if (p->first) {
        char f = p->first;
        uint32_t late = now - p->first_ms;
        bool help = (f == '9' && k == '1') || (f == k && (k == '1' || k == '9'));
        p->first = 0;
        if ((help && late < HELP) || (!p->answered && k >= '0' && k <= '9' && late < FIRST)) dial(p, f);
    }
    dial(p, k);
}

static void feel(ahoy_phone *p, const ahoy_hands *h) {
    if (p->speaker) {
        p->button = h->button ? 2 : p->button ? p->button - 1 : 0;
        if (p->button == 2 && !p->pressed) {
            p->pressed = true;
            if (p->up) hang(p); else lift(p);
        } else if (!p->button) {
            p->pressed = false;
        }
    } else {
        p->hook = h->up == p->lifted ? 0 : p->hook + 1;
        if (p->hook == 3) { // a handset takes a moment to lie still
            p->lifted = h->up;
            p->hook = 0;
            if (p->lifted) lift(p); else hang(p);
        }
    }
    uint16_t fresh = h->keys & ~(p->held | p->held_before);
    p->held_before = p->held;
    p->held = h->keys;
    int down = 0;
    for (int i = 0; i < 12; i++) down += h->keys >> i & 1;
    for (int i = 0; i < 12 && down <= 2; i++) // more at once is a hand that lies on the phone
        if (fresh == 1 << i) key(p, AHOY_KEYS[i]);
}

/* ---------- sound ---------- */

// A phone without a handset hears its own speaker, and the other side would hear itself. So the microphone is nearly
// closed while the speaker is loud, except when somebody here is louder still.
static void manners(ahoy_phone *p, int16_t mic[AHOY_FRAME], int loud) {
    if (loud >= p->echo) {
        p->echo = loud;
        p->echo_for = 10;
    } else if (p->echo_for > 0) {
        p->echo_for--; // it takes a while until the room is quiet
    } else {
        p->echo = loud;
    }
    float to = p->echo > 700 && sound_loud(mic) < 2 * p->echo ? .05f : 1;
    for (int i = 0; i < AHOY_FRAME; i++) {
        p->open += (to - p->open) / (to < p->open ? 20 : 400); // it closes quickly and opens gently
        mic[i] = (int16_t)((float)mic[i] * p->open);
    }
}

void ahoy_tick(ahoy_phone *p, const ahoy_hands *hands, const int16_t mic[AHOY_FRAME], int16_t ear[AHOY_FRAME], int16_t bell[AHOY_FRAME]) {
    memset(ear, 0, AHOY_FRAME * sizeof *ear);
    memset(bell, 0, AHOY_FRAME * sizeof *bell);
    listen(p);
    feel(p, hands);
    atomic_store(&p->busy, p->up);
    if (p->ringing) p->bell_at = sound_bell(bell, p->pattern, p->bell_at);
    if (!p->up || p->gone) return;
    if (p->was) {
        ahoy_steady_next(&p->heard, ear);
        int16_t m[AHOY_FRAME];
        uint8_t b[AHOY_FRAME];
        memcpy(m, mic, sizeof m);
        if (p->speaker) manners(p, m, sound_loud(ear));
        for (int i = 0; i < AHOY_FRAME; i++) b[i] = ahoy_to_ulaw(m[i]);
        // While the way is blocked the pipe fills up. Half of it is for words: a 911 that is dialed now must still get out.
        if (pipe_waits(&p->out) < sizeof p->out.b / 2) ahoy_put(&p->out, 's', b, AHOY_FRAME);
    } else if (ahoy_ms() - p->alone > 3000) { // a short hole is no reason to beep
        sound_no_way(ear, &p->tone_at);
        if (p->speaker && ++p->no_way > ALONE) { // and nobody has to come and hang up
            hang(p);
            return;
        }
    }
    if (p->note && !sound_note(ear, p->note, &p->note_at)) p->note = 0;
}

ahoy_look ahoy_looks(const ahoy_phone *p) { return p->ringing ? AHOY_RINGING : p->up ? AHOY_UP : p->state; }

/* ---------- the beginning ---------- */

void ahoy_start(ahoy_phone *p, const char *secret, const char *name, const char *app, bool speaker, bool keys) {
    memset(p, 0, sizeof *p);
    snprintf(p->secret, sizeof p->secret, "%s", secret);
    snprintf(p->name, sizeof p->name, "%s", name);
    snprintf(p->app, sizeof p->app, "%s", app);
    p->speaker = speaker;
    p->keys = keys;
    p->open = 1;
    p->alone = ahoy_ms();
}

void ahoy_secret(char to[33]) {
    uint8_t b[16];
    ahoy_random(b, sizeof b);
    for (int i = 0; i < 16; i++) snprintf(to + 2 * i, 3, "%02x", b[i]);
}
