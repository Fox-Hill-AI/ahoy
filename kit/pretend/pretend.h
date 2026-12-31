// Pretend hands, a hum for a voice, and an ear that knows tones. With these a test plays with a phone that has no
// hardware: the one in ../linux and the one on the emulated chip in ../esp32.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include "ahoy.h"

// pretend_do takes one line: "up", "down", "button", "key 5", "keys 911" or "hum 600".
void pretend_do(const char *line);

// pretend_hands and pretend_mic are called once for every tick, before it.
void pretend_hands(ahoy_hands *h);
void pretend_mic(int16_t mic[AHOY_FRAME]);

// pretend_look prints what has changed, after the tick: "phone: ready", "phone: ringing Dad 2", "phone: hears 350 440".
void pretend_look(const ahoy_phone *p, const int16_t ear[AHOY_FRAME], const int16_t bell[AHOY_FRAME]);
