// Tests of the phone, for a computer: cc -I. test.c phone.c sound.c wire.c -lm. "go test ./kit" runs them.
//
// SPDX-License-Identifier: Apache-2.0
#include "ahoy.h"
#include "sound.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static uint32_t clock_ms;
static uint32_t dice = 1;
static int bad;

uint32_t ahoy_ms(void) { return clock_ms; }
void ahoy_random(void *to, size_t n) {
    for (uint8_t *b = to; n--;) *b++ = (uint8_t)((dice = dice * 1103515245 + 12345) >> 16);
}

#define WANT(ok, ...) do { if (!(ok)) { bad++; printf("%s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); puts(""); } } while (0)

/* ---------- small things ---------- */

static void ulaw(void) {
    for (int b = 0; b < 256; b++) WANT(b == 0x7F || ahoy_to_ulaw(ahoy_from_ulaw((uint8_t)b)) == b, "%02x becomes %d and %02x", b, ahoy_from_ulaw((uint8_t)b), ahoy_to_ulaw(ahoy_from_ulaw((uint8_t)b)));
    for (int s = -32768; s < 32768; s += 7) {
        int off = abs(s - ahoy_from_ulaw(ahoy_to_ulaw((int16_t)s)));
        WANT(off <= abs(s) / 16 + 8, "%d is off by %d", s, off);
    }
}

static void json(void) {
    char b[16];
    const char *j = " { \"say\" : \"type\", \"x\":{\"type\":\"no\",\"y\":[1,{\"a\":\"}\"}]},\"n\":null, \"type\":\"ring\",\"name\":\"Zo\\u00eb \\ud83d\\ude00 \\\"M\\\"\", \"pattern\":4,\"minus\":-12}";
    WANT(ahoy_text(j, "type", b, sizeof b) && !strcmp(b, "ring"), "type is %s", b);
    WANT(ahoy_text(j, "name", b, sizeof b) && !strcmp(b, "Zoë 😀 \"M\""), "name is %s", b);
    WANT(ahoy_text(j, "name", b, 9) && !strcmp(b, "Zoë "), "a short name is %s", b); // no half letters
    WANT(!ahoy_text(j, "n", b, sizeof b) && !ahoy_text(j, "y", b, sizeof b) && !ahoy_text(j, "pattern", b, sizeof b), "that is no text");
    WANT(ahoy_number(j, "pattern", 1) == 4 && ahoy_number(j, "minus", 1) == -12 && ahoy_number(j, "name", 7) == 7 && ahoy_number(j, "?", 7) == 7, "the numbers are wrong");
    const char *broken[] = {"", "{", "[]", "{\"type", "{\"type\"", "{\"type\":", "{\"type\":\"", "{\"a\":[}", "{\"a\":\"\\", "{\"a\" 1}", "{\"type\":\"\\u12", "{,}", "{\"a\":{\"b\":\"c}"};
    for (size_t i = 0; i < sizeof broken / sizeof *broken; i++) {
        ahoy_text(broken[i], "type", b, sizeof b);
        WANT(!*b, "%s has a type: %s", broken[i], b);
        ahoy_number(broken[i], "type", 0);
    }
}

static void ways(void) {
    static const struct { const char *at, *near, *typed; int n; const char *want; } c[] = {
        {"", "", "", 0, "ahoy.local:80 plain ahoy.local"},
        {"", "", "", 1, ""},
        {"", "", "192.168.1.20", 0, "192.168.1.20:80 plain 192.168.1.20"},
        {"", "", "192.168.1.20:8080/x", 0, "192.168.1.20:8080 plain 192.168.1.20"},
        {"", "", "Box.local", 0, "Box.local:80 plain Box.local"},
        {"", "", "box", 0, "box:80 plain box"},
        {"", "", " ahoy.example.org ", 0, "ahoy.example.org:443 tls ahoy.example.org"},
        {"", "", "https://ahoy.example.org:8443/#x", 0, "ahoy.example.org:8443 tls ahoy.example.org"},
        {"https://a.ts.net", "192.168.1.20:443", "192.168.1.20", 0, "192.168.1.20:443 tls a.ts.net"},
        {"https://a.ts.net", "192.168.1.20:443", "192.168.1.20", 1, "a.ts.net:443 tls a.ts.net"},
        {"https://a.ts.net", "192.168.1.20:443", "192.168.1.20", 2, ""}, // never without TLS again
        {"https://a.ts.net", "", "", 0, "a.ts.net:443 tls a.ts.net"},
        {"https://a.ts.net", "", "", 1, ""},
        {"http://192.168.1.5:8080", "", "box.local", 0, "192.168.1.5:8080 plain 192.168.1.5"},
        {"http://192.168.1.5:8080", "", "box.local", 1, "box.local:80 plain box.local"},
        {"", "", "a:b:99999", 0, ""},
    };
    for (size_t i = 0; i < sizeof c / sizeof *c; i++) {
        ahoy_way w;
        char b[200] = "";
        if (ahoy_find(c[i].at, c[i].near, c[i].typed, c[i].n, &w)) snprintf(b, sizeof b, "%s:%d %s %s", w.host, w.port, w.tls ? "tls" : "plain", w.name);
        WANT(!strcmp(b, c[i].want), "way %d of %s %s %s is %s", c[i].n, c[i].at, c[i].near, c[i].typed, b);
    }
}

static void pipes(void) {
    static ahoy_pipe p;
    uint8_t b[AHOY_MOST], got[AHOY_MOST], kind;
    unsigned put = 0, taken = 0;
    for (int round = 0; round < 20000; round++) {
        int n = rand() % (AHOY_MOST + 1);
        memset(b, (int)(put % 251), sizeof b);
        if (rand() % 2 && ahoy_put(&p, (uint8_t)n, b, n)) put++;
        if (rand() % 2 && (n = ahoy_take(&p, &kind, got, sizeof got)) >= 0) {
            WANT((uint8_t)n == kind, "%d bytes instead of %d", n, kind);
            for (int i = 0; i < n; i++) if (got[i] != taken % 251) { WANT(false, "message %u is broken", taken); break; }
            taken++;
        }
    }
    WANT(taken > 5000, "only %u came through", taken);
    WANT(!ahoy_put(&p, 0, b, AHOY_MOST + 1), "that was too long");
}

static void steady(void) {
    static ahoy_steady s;
    uint8_t f[AHOY_FRAME];
    int16_t out[AHOY_FRAME];
    memset(f, 0x80, sizeof f); // loud
    ahoy_steady_put(&s, f, sizeof f);
    ahoy_steady_put(&s, f, sizeof f);
    WANT(!ahoy_steady_next(&s, out) && out[0] == 0, "it doesn't wait");
    ahoy_steady_put(&s, f, sizeof f);
    int n = 0;
    while (ahoy_steady_next(&s, out)) n++;
    WANT(n == 3 && s.n == 0, "%d frames came out", n);
    for (int i = 0; i < 50; i++) ahoy_steady_put(&s, f, sizeof f); // after a hole
    WANT(s.n <= 10 * AHOY_FRAME, "%d wait", s.n);
    for (int i = 0; i < 1000; i++) {
        WANT(ahoy_steady_next(&s, out), "a hole at %d", i);
        ahoy_steady_put(&s, f, sizeof f);
    }
    WANT(s.n <= 4 * AHOY_FRAME, "after 20 seconds still %d wait", s.n);
    static uint8_t long_one[3 * AHOY_MOST];
    ahoy_steady_put(&s, long_one, sizeof long_one);
}

/* ---------- a phone, and the test in the place of Ahoy ---------- */

static ahoy_phone p;
static ahoy_hands h;
static int16_t mic[AHOY_FRAME], ear[AHOY_FRAME], bell[AHOY_FRAME];
static char said[1000]; // what the phone said, without the hello
static int frames;

static void run(int ticks) {
    static uint8_t b[AHOY_MOST + 1];
    while (ticks--) {
        uint8_t kind;
        clock_ms += 20;
        ahoy_tick(&p, &h, mic, ear, bell);
        for (int n; (n = ahoy_take(&p.out, &kind, b, AHOY_MOST)) >= 0;) {
            b[n] = 0;
            char type[10], key[4] = "";
            if (kind == 's') { frames++; continue; }
            ahoy_text((char *)b, "type", type, sizeof type);
            ahoy_text((char *)b, "key", key, sizeof key);
            snprintf(said + strlen(said), sizeof said - strlen(said), "%s%s%s", *said ? " " : "", type, key);
        }
    }
}

static void press(char k, int ticks) {
    h.keys = (uint16_t)(1 << (strchr(AHOY_KEYS, k) - AHOY_KEYS));
    run(ticks);
    h.keys = 0;
    run(3);
}

static void ahoy_says(const char *json) { ahoy_put(&p.in, 't', json, (int)strlen(json)); run(1); }

static void begin(bool speaker) {
    memset(&h, 0, sizeof h);
    clock_ms += 100000;
    *said = 0;
    ahoy_start(&p, "0123456789abcdef0123456789abcdef", "Tin \"can\"", "test", speaker, true);
    atomic_store(&p.on, 1);
    run(1);
    WANT(!strcmp(said, "hello"), "it begins with %s", said);
    *said = 0;
    ahoy_says("{\"type\":\"is\",\"state\":\"ready\"}");
    WANT(ahoy_looks(&p) == AHOY_READY, "it isn't ready");
}

static void expect(int line, const char *want) {
    if (strcmp(said, want)) { bad++; printf("test.c:%d: it said \"%s\", not \"%s\"\n", line, said, want); }
    *said = 0;
}
#define SAYS(want) expect(__LINE__, want)

static void handset(void) {
    begin(false);
    press('5', 3);
    SAYS(""); // nobody has it in the hand
    h.up = true;
    run(1);
    h.up = false; // it only shook
    run(5);
    SAYS("");
    h.up = true;
    run(5);
    SAYS("lift");
    WANT(ahoy_looks(&p) == AHOY_UP && frames > 0, "nobody hears it");
    press('1', 5);
    press('1', 1);
    SAYS("key1 key1");
    h.keys = 1; run(2); h.keys = 3; run(2); h.keys = 2; run(2); h.keys = 0; run(3); // 1, and 2 before 1 is let go
    SAYS("key1 key2");
    h.keys = 0xFFF; run(3); h.keys = 0; run(3);
    SAYS("");
    ahoy_says("{\"type\":\"hang\"}");
    frames = 0;
    press('3', 3);
    WANT(frames == 0, "it goes on listening after Ahoy has hung up");
    SAYS("");
    h.up = false;
    run(5);
    SAYS("hang");

    ahoy_says("{\"type\":\"ring\",\"name\":\"Mia\",\"pattern\":2}");
    WANT(ahoy_looks(&p) == AHOY_RINGING && !strcmp(p.caller, "Mia"), "it doesn't ring");
    run(3);
    WANT(sound_loud(bell) > 10000 && sound_loud(ear) == 0, "the bell is silent");
    h.up = true;
    run(5);
    SAYS("lift");
    WANT(ahoy_looks(&p) == AHOY_UP && sound_loud(bell) == 0, "it rings on");

    atomic_store(&p.on, 0); // the Wi-Fi is gone
    run(100);
    WANT(sound_loud(ear) == 0, "it beeps at once");
    int most = 0;
    for (int i = 0; i < 100; i++) run(1), most = sound_loud(ear) > most ? sound_loud(ear) : most;
    WANT(most > 1000, "nobody hears that there is no way");
    SAYS("");
    most = 0;
    run(1500);
    for (int i = 0; i < 100; i++) run(1), most = sound_loud(ear) > most ? sound_loud(ear) : most;
    WANT(p.up && most > 1000, "a handset that is off the hook stops beeping");
    atomic_store(&p.on, 2);
    run(1);
    SAYS("hello");

    // Nothing gets out for a while. The words still do, once it goes on.
    uint8_t f[AHOY_FRAME], kind;
    for (int i = 0; i < 2000; i++) ahoy_tick(&p, &h, mic, ear, bell);
    static const uint8_t c[] = {1 << 1, 0, 1 << 1, 0}; // 1, and again
    for (size_t i = 0; i < sizeof c; i++) for (int k = 0; k < 3; k++) h.keys = c[i], ahoy_tick(&p, &h, mic, ear, bell);
    int keys = 0;
    while (ahoy_take(&p.out, &kind, f, sizeof f) >= 0) keys += kind == 't';
    WANT(keys == 2, "%d of 2 keys got through", keys);
}

static void speaker(void) {
    begin(true);
    h.button = true; run(10); h.button = false; run(3);
    SAYS("lift");
    h.button = true; run(1); h.button = false; run(3);
    SAYS("hang");
    press('5', 3);
    SAYS("lift key5");
    ahoy_says("{\"type\":\"hang\"}");
    WANT(ahoy_looks(&p) == AHOY_READY, "it is still in use");
    SAYS("");
    clock_ms += 10000;

    static const struct { int calm; const char *keys, *want; } c[] = { // while it rings, or so long after it
        {-1, "5", "lift"}, {-1, "55", "lift key5"}, {-1, "911", "lift key9 key1 key1"}, {-1, "112", "lift key1 key1 key2"}, {-1, "999", "lift key9 key9 key9"},
        {-1, "12", "lift key2"}, {500, "5", "lift"}, {500, "55", "lift key5 key5"}, {500, "0", "lift key0"}, {3000, "5", "lift key5"},
    };
    for (size_t i = 0; i < sizeof c / sizeof *c; i++) {
        ahoy_says("{\"type\":\"ring\",\"name\":\"Mia\"}");
        run(20);
        if (c[i].calm >= 0) ahoy_says("{\"type\":\"quiet\"}"), clock_ms += (uint32_t)c[i].calm;
        for (const char *k = c[i].keys; *k; k++) press(*k, 3);
        if (strcmp(said, c[i].want)) WANT(false, "%s after %d ms: %s", c[i].keys, c[i].calm, said);
        ahoy_says("{\"type\":\"hang\"}");
        *said = 0;
        clock_ms += 10000;
    }

    // Nobody has to come and hang up a phone that can't call.
    h.button = true; run(3); h.button = false; run(3);
    *said = 0;
    atomic_store(&p.on, 0);
    run(150 + 14 * 50);
    WANT(p.up, "it gives up too early");
    run(2 * 50);
    WANT(!p.up && sound_loud(ear) == 0, "it beeps forever");
    h.button = true; run(3); h.button = false; run(3);
    for (int i = 0; i < 4; i++) { // Ahoy is there, but doesn't want it
        atomic_store(&p.on, (unsigned)(10 + i));
        run(5);
        atomic_store(&p.on, 0);
        run(8 * 50);
    }
    WANT(!p.up, "it beeps forever when Ahoy says no");
    atomic_store(&p.on, 3);
    run(1);
    *said = 0;
    clock_ms += 10000;

    // The other side doesn't hear itself.
    h.button = true; run(3); h.button = false; run(3);
    uint8_t f[AHOY_FRAME], got[AHOY_FRAME], kind;
    int loud = 0;
    memset(f, ahoy_to_ulaw(8000), sizeof f);
    for (int i = 0; i < AHOY_FRAME; i++) mic[i] = i / 4 % 2 ? 4000 : -4000;
    for (int i = 0; i < 50; i++) {
        ahoy_put(&p.in, 's', f, sizeof f);
        ahoy_tick(&p, &h, mic, ear, bell);
        while (ahoy_take(&p.out, &kind, got, sizeof got) >= 0) loud = kind == 's' ? abs(ahoy_from_ulaw(got[80])) : loud;
    }
    WANT(loud < 400, "the other side hears itself: %d", loud);
    for (int i = 0; i < AHOY_FRAME; i++) mic[i] = i / 4 % 2 ? 20000 : -20000;
    for (int i = 0; i < 50; i++) {
        ahoy_put(&p.in, 's', f, sizeof f);
        ahoy_tick(&p, &h, mic, ear, bell);
        while (ahoy_take(&p.out, &kind, got, sizeof got) >= 0) loud = kind == 's' ? abs(ahoy_from_ulaw(got[80])) : loud;
    }
    WANT(loud > 15000, "nobody can interrupt: %d", loud);
    memset(mic, 0, sizeof mic);
}

/* ---------- a server that means no good ---------- */

static struct { uint8_t b[6000]; int n, at, frames, texts; bool wrong; } net;

static int net_read(void *with, void *to, int most, int ms) {
    (void)with;
    clock_ms += (uint32_t)ms;
    if (net.at >= net.n) return clock_ms % 7 ? 0 : -1;
    int n = 1 + rand() % 400;
    n = n > most ? most : n;
    n = n > net.n - net.at ? net.n - net.at : n;
    memcpy(to, net.b + net.at, (size_t)n);
    net.at += n;
    return n;
}

static int net_write(void *with, const void *from, int n) {
    (void)with; (void)n;
    const uint8_t *b = from;
    if (!memcmp(b, "GET ", 4)) return 0;
    if (!(b[1] & 0x80)) net.wrong = true; // every frame of a client has to be masked
    net.frames++;
    return 0;
}

static void evil(void) {
    // The test always throws the same dice, so it knows the answer that belongs to the key.
    ahoy_wire w = {.read = net_read, .write = net_write};
    static const char hello[] = "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nsec-websocket-accept:  %s\r\nX: y\r\n\r\n";
    begin(false);
    for (int round = 0; round < 30000; round++) {
        dice = 1;
        net.at = 0;
        net.n = snprintf((char *)net.b, sizeof net.b, hello, round == 1 ? "AAAAAAAAAAAAAAAAAAAAAAAAAAA=" : "HLmtlSmcvkq+plNV+hb2f+r7wBk=");
        int size = rand() % 4000;
        for (int i = 0; i < size; i++) net.b[net.n + i] = (uint8_t)rand();
        if (round % 2 && size > 300) { // a good beginning
            static const char m[] = "{\"type\":\"is\",\"state\":\"ready\",\"at\":\"https://a.b\"}";
            net.b[net.n] = round % 4 == 1 ? 0x81 : 0x01;
            net.b[net.n + 1] = sizeof m - 1;
            memcpy(net.b + net.n + 2, m, sizeof m - 1);
            net.b[net.n + 1 + sizeof m] = (uint8_t[]){0x82, 0x80, 0x89, 0x8A, 0x88, 0x01, 0x02}[rand() % 7];
            net.b[net.n + 2 + sizeof m] = (uint8_t)(rand() % 127);
        }
        net.n += size;
        const char *why = ahoy_string(&p, &w, "ahoy.example.org");
        if (round == 0) WANT(strcmp(why, "something else than Ahoy answers there"), "it doesn't know the right answer (%s)", why);
        if (round == 1) WANT(!strcmp(why, "something else than Ahoy answers there"), "it takes a wrong answer: %s", why);
        run(2);
        *said = 0;
    }
    WANT(!net.wrong, "a frame wasn't masked");
    for (int i = 0; i < 3000; i++) { // not even the first words are right
        net.at = 0;
        net.n = rand() % 3000;
        for (int k = 0; k < net.n; k++) net.b[k] = (uint8_t)(rand() % 3 ? rand() : "HTTP/1.1 101\r\n"[rand() % 14]);
        if (i % 2) memcpy(net.b, "HTTP/1.1 101 x\r\n", 16);
        ahoy_string(&p, &w, "ahoy.example.org");
    }
}

int main(void) {
    ulaw();
    json();
    ways();
    pipes();
    steady();
    handset();
    speaker();
    evil();
    puts(bad ? "FAIL" : "ok");
    return bad > 0;
}
