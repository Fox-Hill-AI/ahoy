// The sounds of a phone.
//
// SPDX-License-Identifier: Apache-2.0
#include "sound.h"

#include <math.h>
#include <stdlib.h>
#include <string.h>

/* ---------- mu-law: 14 bits of loudness in 8, more exact where it is quiet ---------- */

uint8_t ahoy_to_ulaw(int16_t s) {
    int v = s < 0 ? -(int)s : s, sign = s < 0 ? 0x80 : 0, e = 7;
    v = (v > 32635 ? 32635 : v) + 132;
    while (e > 0 && !(v & 0x80 << e)) e--;
    return (uint8_t)~(sign | e << 4 | (v >> (e + 3) & 15));
}

int16_t ahoy_from_ulaw(uint8_t b) {
    b = (uint8_t)~b;
    int v = (((b & 15) << 3) + 132) << (b >> 4 & 7);
    return (int16_t)(b & 0x80 ? 132 - v : v - 132);
}

/* ---------- even sound out of clumps ---------- */

// It waits a little before it begins, so that small holes don't show. What is too old is dropped and never played late:
// people would talk over each other. The server does the same with the sound from here, see internal/twine/steady.go.

enum { SETTLE = 3 * AHOY_FRAME, TOO_MUCH = 10 * AHOY_FRAME, KEEP = 4 * AHOY_FRAME, WATCH = 100 };

void ahoy_steady_put(ahoy_steady *s, const uint8_t *ulaw, int n) {
    if (n > AHOY_MOST) { ulaw += n - AHOY_MOST; n = AHOY_MOST; }
    for (int i = 0; i < n; i++) s->b[s->n++] = ahoy_from_ulaw(ulaw[i]);
    if (s->n > TOO_MUCH) { // there was a hole, and now everything comes at once
        memmove(s->b, s->b + s->n - KEEP, KEEP * sizeof *s->b);
        s->n = s->low = KEEP;
        s->beats = 0;
    }
}

static void drop(ahoy_steady *s, int n) {
    s->n -= n;
    memmove(s->b, s->b + n, (size_t)s->n * sizeof *s->b);
}

bool ahoy_steady_next(ahoy_steady *s, int16_t to[AHOY_FRAME]) {
    if ((!s->going && s->n < SETTLE) || s->n < AHOY_FRAME) {
        s->going = false;
        memset(to, 0, AHOY_FRAME * sizeof *to);
        return false;
    }
    if (!s->going) {
        s->going = true;
        s->low = s->n;
        s->beats = 0;
    }
    memcpy(to, s->b, AHOY_FRAME * sizeof *to);
    drop(s, AHOY_FRAME);
    if (s->n < s->low) s->low = s->n;
    if (++s->beats >= WATCH) {
        if (s->low >= SETTLE) drop(s, AHOY_FRAME); // it never came close to running dry, so the talk can be quicker
        s->low = s->n;
        s->beats = 0;
    }
    return true;
}

/* ---------- tones ---------- */

static float edge(int at, int all, int soft) { // so that it doesn't click
    float a = (float)(at + 1) / (float)soft, b = (float)(all - at) / (float)soft;
    a = a < b ? a : b;
    return a < 1 ? a : 1;
}

static float wave(float hz, int at) { return sinf(6.2831853f * hz * (float)at / AHOY_RATE); }

// The rhythms of the bell, in milliseconds of sound and silence. The first one is the usual one. They are the same as on the
// Raspberry Pi, see internal/hat/tones.go.
static const uint16_t rhythms[5][8] = {
    {1600, 2400},
    {600, 300, 600, 2500},
    {300, 200, 300, 200, 900, 2100},
    {900, 250, 300, 2550},
    {250, 150, 250, 150, 250, 150, 250, 1550}, // supper
};

// Two notes that take turns are easier to notice than one, and also come out of a very small speaker.
int sound_bell(int16_t to[AHOY_FRAME], int pattern, int at) {
    enum { HALF = AHOY_RATE / 40 }; // 20 times a second
    const uint16_t *r = rhythms[pattern >= 1 && pattern <= 5 ? pattern - 1 : 0];
    int all = 0;
    for (int i = 0; i < 8; i++) all += r[i] * (AHOY_RATE / 1000);
    for (int i = 0; i < AHOY_FRAME; i++, at = (at + 1) % all) {
        int t = at, n = 0, len;
        while (t >= (len = r[n] * (AHOY_RATE / 1000))) t -= len, n++;
        to[i] = n % 2 ? 0 : (int16_t)(15000 * wave(t / HALF % 2 ? 1108.7f : 880, t % HALF) * edge(t, len, 80) * edge(t % HALF, HALF, 10));
    }
    return at;
}

// The two notes of a key, for the ear of whoever pressed it. False when it is over.
bool sound_note(int16_t to[AHOY_FRAME], char key, int *at) {
    static const float low[] = {697, 770, 852, 941}, high[] = {1209, 1336, 1477};
    enum { LONG = AHOY_RATE * 12 / 100 };
    const char *k = strchr(AHOY_KEYS, key);
    if (!key || !k || *at >= LONG) return false;
    int n = (int)(k - AHOY_KEYS);
    for (int i = 0; i < AHOY_FRAME && *at < LONG; i++, ++*at)
        to[i] = sound_add(to[i], (int)(2500 * (wave(low[n / 3], *at) + wave(high[n % 3], *at)) * edge(*at, LONG, 40)));
    return true;
}

// The fast beeping of a telephone that can't call.
void sound_no_way(int16_t to[AHOY_FRAME], int *at) {
    for (int i = 0; i < AHOY_FRAME; i++, *at = (*at + 1) % (AHOY_RATE / 2))
        to[i] = *at < AHOY_RATE / 4 ? (int16_t)(2500 * (wave(480, *at) + wave(620, *at)) * edge(*at, AHOY_RATE / 4, 40)) : 0;
}

int16_t sound_add(int a, int b) {
    int v = a + b;
    return (int16_t)(v > 32767 ? 32767 : v < -32768 ? -32768 : v);
}

int sound_loud(const int16_t b[AHOY_FRAME]) {
    int most = 0;
    for (int i = 0; i < AHOY_FRAME; i++) most = abs(b[i]) > most ? abs(b[i]) : most;
    return most;
}
