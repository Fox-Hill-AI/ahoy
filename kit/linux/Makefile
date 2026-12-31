# SPDX-License-Identifier: Apache-2.0
CFLAGS ?= -O2
FLAGS = -std=c11 -D_GNU_SOURCE -Wall -Wextra -Wshadow -I../core -I../pretend
SOURCES = phone.c ../pretend/pretend.c ../core/phone.c ../core/sound.c ../core/wire.c

phone: $(SOURCES) ../core/ahoy.h ../core/pipe.h ../core/sound.h ../pretend/pretend.h
	$(CC) $(CFLAGS) $(FLAGS) -o $@ $(SOURCES) -lm -lpthread

clean:
	rm -f phone
