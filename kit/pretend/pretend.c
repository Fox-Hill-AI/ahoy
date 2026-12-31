// SPDX-License-Identifier: Apache-2.0
#include "pretend.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static atomic_bool up, button;
static atomic_int hum;
static ahoy_pipe keys; // that wait to be pressed

void pretend_do(const char *line) {
    if (!strncmp(line, "up", 2)) atomic_store(&up, true);
    else if (!strncmp(line, "down", 4)) atomic_store(&up, false);
    else if (!strncmp(line, "button", 6)) atomic_store(&button, true);
    else if (!strncmp(line, "hum ", 4)) atomic_store(&hum, atoi(line + 4));
    else if (!strncmp(line, "key", 3) && strchr(line, ' '))
        for (const char *k = strchr(line, ' ') + 1; *k && strchr(AHOY_KEYS, *k); k++) ahoy_put(&keys, 0, k, 1);
}

void pretend_hands(ahoy_hands *h) {
    static int at, pressed;
    static uint16_t down;
    if (at == 0) {
        uint8_t kind;
        char k;
        down = ahoy_take(&keys, &kind, &k, 1) == 1 ? (uint16_t)(1 << (strchr(AHOY_KEYS, k) - AHOY_KEYS)) : 0;
        if (down) at = 9;
    } else {
        at--;
    }
    if (atomic_exchange(&button, false)) pressed = 5;
    h->up = atomic_load(&up);
    h->button = pressed > 0 && pressed--;
    h->keys = at > 4 ? down : 0;
}

void pretend_mic(int16_t mic[AHOY_FRAME]) {
    static int at;
    float hz = (float)atomic_load(&hum);
    for (int i = 0; i < AHOY_FRAME; i++, at = (at + 1) % AHOY_RATE)
        mic[i] = (int16_t)(9000 * sinf(6.2831853f * hz * (float)at / AHOY_RATE));
}

// share is how much of a sound is this pitch.
static float share(const int16_t *b, int n, float hz) {
    float c = 2 * cosf(6.2831853f * hz / AHOY_RATE), s1 = 0, s2 = 0, all = 0;
    for (int i = 0; i < n; i++) {
        float v = (float)b[i], s0 = v + c * s1 - s2;
        s2 = s1, s1 = s0, all += v * v;
    }
    return all < 1e6f ? 0 : 2 * (s1 * s1 + s2 * s2 - c * s1 * s2) / ((float)n * all);
}

void pretend_look(const ahoy_phone *p, const int16_t ear[AHOY_FRAME], const int16_t bell[AHOY_FRAME]) {
    static const char *const names[] = {"alone", "new", "wait", "ready", "ringing", "up"};
    static const int pitches[] = {350, 440, 480, 600, 620, 770, 880, 900, 1336};
    static ahoy_look was = (ahoy_look)-1;
    static int16_t last[8 * AHOY_FRAME];
    static int n;
    static char heard[80] = " nothing";
    ahoy_look is = ahoy_looks(p);
    if (is != was) {
        if (is == AHOY_RINGING) printf("phone: ringing %s %d\n", p->caller, p->pattern);
        else printf("phone: %s\n", names[is]);
        was = is;
    }
    for (int i = 0; i < AHOY_FRAME; i++) last[n * AHOY_FRAME + i] = (int16_t)(ear[i] | bell[i]); // only one of them says something
    if (++n == 8) {
        char now[80] = "";
        n = 0;
        for (size_t i = 0; i < sizeof pitches / sizeof *pitches; i++)
            if (share(last, 8 * AHOY_FRAME, (float)pitches[i]) > .2f) snprintf(now + strlen(now), sizeof now - strlen(now), " %d", pitches[i]);
        if (!*now) strcpy(now, " nothing");
        if (strcmp(now, heard)) printf("phone: hears%s\n", strcpy(heard, now));
    }
    fflush(stdout);
}
