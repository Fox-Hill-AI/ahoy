// The way to Ahoy.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include "ahoy.h"
#include "board.h"

void net_start(void);
void net_run(ahoy_phone *p); // never comes back
void net_setup(void);        // somebody wants to change the Wi-Fi
board_state net_state(void);

void setup_run(void); // the page for the Wi-Fi. It comes back when somebody has filled it in, or after ten minutes
