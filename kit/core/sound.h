// The sounds of a phone, for phone.c.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include "ahoy.h"

int sound_bell(int16_t to[AHOY_FRAME], int pattern, int at); // gives where the next one starts
bool sound_note(int16_t to[AHOY_FRAME], char key, int *at);
void sound_no_way(int16_t to[AHOY_FRAME], int *at);
int16_t sound_add(int a, int b);
int sound_loud(const int16_t b[AHOY_FRAME]);
