// What a board has to do. There is one file for each board: to make a phone of another one, write that file.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include "ahoy.h"

extern const bool board_speaker; // it has no handset

void board_start(void);

// board_hear gives 20 ms from the microphone, and waits until they are there. So it is the clock of the whole phone.
void board_hear(int16_t mic[AHOY_FRAME]);

// board_play plays 20 ms: ear on the handset, and bell on the loudspeaker.
void board_play(const int16_t ear[AHOY_FRAME], const int16_t bell[AHOY_FRAME]);

// board_hands looks at the keys, the hook and the button. setup is true when somebody holds the button for the Wi-Fi setup.
void board_hands(ahoy_hands *h, bool *setup);

typedef enum { BOARD_CALLS, BOARD_NO_WIFI, BOARD_SETUP } board_state;

// board_show is called after every step, for the lights.
void board_show(const ahoy_phone *p, board_state s);
