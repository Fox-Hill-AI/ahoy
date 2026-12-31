// What the phone remembers when it has no power.
//
// SPDX-License-Identifier: Apache-2.0
#pragma once

#include <stdbool.h>
#include <stddef.h>

void store_start(void);
bool store_get(const char *what, char *to, size_t size); // false and an empty text when there is none
void store_set(const char *what, const char *value);     // writes only what has changed
