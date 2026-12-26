// The pipes between the two loops, for string.c and phone.c.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include "ahoy.h"

// What goes through them: 's' is sound, 't' is a text, and 'h' is a text that is a hello.

unsigned pipe_waits(ahoy_pipe *p); // bytes
void pipe_clear(ahoy_pipe *p);     // only for the side that takes
