// A phone for Ahoy, in plain C, for any chip or computer that has a network, a microphone and a speaker.
//
// It needs two loops. One belongs to the hands and the sound. It runs every 20 ms and calls ahoy_tick. The other belongs
// to the string, which is what we call the connection to Ahoy: it connects, calls ahoy_string, and starts again when that
// comes back. They may be two tasks, two threads or two cores: nothing here needs a lock.
//
// Nothing here knows a chip, a board or an operating system. ../linux and ../esp32 do, and show how to use it. What goes
// over the string is explained in docs/make-a-phone.md.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include <stdatomic.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#define AHOY_RATE 8000              // samples a second
#define AHOY_FRAME 160              // samples in 20 ms
#define AHOY_KEYS "123456789*0#"    // the bits of ahoy_hands.keys, the lowest first
#define AHOY_PATH "/api/v1/line"
#define AHOY_MOST 1024              // bytes in one message

/* ---------- what your chip or computer has to bring ---------- */

uint32_t ahoy_ms(void);                    // milliseconds since some moment. It may start again at 0 after 49 days
void ahoy_random(void *to, size_t n);      // real chance, good enough for a key

/* ---------- the phone ---------- */

// ahoy_pipe carries messages from one loop to the other. One side only puts, the other only takes.
typedef struct {
    uint8_t b[8192];
    atomic_uint put, got; // counted on and on
} ahoy_pipe;

// ahoy_steady evens out sound that came over the internet in clumps.
typedef struct {
    int16_t b[10 * AHOY_FRAME + AHOY_MOST];
    int n, low, beats;
    bool going;
} ahoy_steady;

// ahoy_hands is what the hands do right now. No need to filter bouncing contacts.
typedef struct {
    uint16_t keys; // one bit for each key that is down, see AHOY_KEYS
    bool up;       // the handset is off the hook
    bool button;   // the button of a phone without a handset is down: to talk, to answer, to hang up
} ahoy_hands;

// ahoy_look is what a light on the phone should show.
typedef enum {
    AHOY_ALONE,   // no way to Ahoy
    AHOY_NEW,     // it belongs to nobody yet. Lifted, it says what to do
    AHOY_WAIT,    // calls don't work at the moment
    AHOY_READY,   // calls work
    AHOY_RINGING, // somebody calls
    AHOY_UP,      // it is in use
} ahoy_look;

typedef struct {
    // Set by ahoy_start.
    char secret[33], name[32], app[32];
    bool speaker, keys;

    // Between the loops.
    ahoy_pipe in, out;
    atomic_uint on; // which connection this is, or 0
    atomic_bool busy;

    // The loop of the hands and the sound.
    unsigned was;          // the connection it knows about
    uint32_t alone;        // since when there is none
    ahoy_look state;       // without ringing and talking
    bool up;               // in use
    bool gone;             // Ahoy has hung up, and the handset is still off the hook
    bool ringing;
    int pattern, bell_at;  // the bell, and how far it is
    uint32_t rang;         // when the bell stopped
    char caller[48];
    ahoy_steady heard;
    int tone_at, no_way; // the beeping of a phone that can't call, and for how many ticks it has beeped
    char note; int note_at; // the key that is to be heard
    int hook, button; // for how many ticks it has been like that
    bool lifted, pressed;
    uint16_t held, held_before;
    char first; bool answered; uint32_t first_ms; // a key that was meant to answer
    int echo, echo_for; float open; // how loud the speaker was, and how far the microphone is open
} ahoy_phone;

// ahoy_start prepares a phone. secret is 32 random letters and digits that this phone makes once and then keeps, see
// ahoy_secret. speaker is a phone without a handset. keys says that it has all twelve keys.
void ahoy_start(ahoy_phone *p, const char *secret, const char *name, const char *app, bool speaker, bool keys);

// ahoy_secret makes a new secret.
void ahoy_secret(char to[33]);

// ahoy_tick is one 20 ms step. mic is what the microphone heard. ear is for the handset, and bell for the loudspeaker. A
// phone with only one speaker adds them up: never do both have something to say.
void ahoy_tick(ahoy_phone *p, const ahoy_hands *hands, const int16_t mic[AHOY_FRAME], int16_t ear[AHOY_FRAME], int16_t bell[AHOY_FRAME]);

ahoy_look ahoy_looks(const ahoy_phone *p);

/* ---------- the string ---------- */

// ahoy_wire is an open connection, with TLS or without.
typedef struct {
    void *with;
    // read waits up to ms for something. It gives how many bytes came, 0 if none did, and -1 when the connection is over.
    int (*read)(void *with, void *to, int most, int ms);
    // write sends everything. It gives 0, or -1 when the connection is over.
    int (*write)(void *with, const void *from, int n);
    // is hears where this Ahoy is: at is the address that works everywhere, near a shorter way to it at home. Keep them, for
    // ahoy_way. May be NULL.
    void (*is)(void *with, const char *state, const char *at, const char *near);
} ahoy_wire;

// ahoy_string talks to Ahoy until the connection ends, and says why it did. Then wait a second or more and connect again.
// host is the name in the address, for the server.
const char *ahoy_string(ahoy_phone *p, const ahoy_wire *w, const char *host);

// ahoy_way is one way to Ahoy.
typedef struct {
    char host[80]; // where to connect to: a name or an address
    int port;
    bool tls;
    char name[80]; // whose certificate it must be, and the host for ahoy_string
} ahoy_way;

// ahoy_find gives the ways to try, the best first: n is 0, 1 and so on, until it is false. at and near are what the phone was
// told last time, and typed is what somebody typed when they set it up. Each may be empty. A phone that knows an https address
// never goes without TLS again, because its secret would be there for everybody on the Wi-Fi to read.
bool ahoy_find(const char *at, const char *near, const char *typed, int n, ahoy_way *to);

/* ---------- small things ---------- */

uint8_t ahoy_to_ulaw(int16_t s);
int16_t ahoy_from_ulaw(uint8_t b);

void ahoy_steady_put(ahoy_steady *s, const uint8_t *ulaw, int n);
bool ahoy_steady_next(ahoy_steady *s, int16_t to[AHOY_FRAME]);

bool ahoy_put(ahoy_pipe *p, uint8_t kind, const void *b, int n);
int ahoy_take(ahoy_pipe *p, uint8_t *kind, void *to, int most);

// ahoy_text gives a text from a JSON object, and ahoy_number a whole number. False and other are for when there is none.
bool ahoy_text(const char *json, const char *name, char *to, size_t size);
int ahoy_number(const char *json, const char *name, int other);
