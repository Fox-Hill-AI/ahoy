// The Ahoy phone kit: an ESP32-S3 with a microphone, a speaker and twelve keys.
//
// Two tasks. This one moves the sound and looks at the hands every 20 ms. The other one, in net.c, looks after the Wi-Fi and
// the connection to Ahoy. What a phone does is in ../../core, and it is the same on every chip.
//
// SPDX-License-Identifier: Apache-2.0
#include "board.h"
#include "net.h"
#include "store.h"

#include "bootloader_random.h"
#include "esp_app_desc.h"
#include "esp_random.h"
#include "esp_timer.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

#include <stdio.h>
#include <string.h>

static ahoy_phone phone;

uint32_t ahoy_ms(void) { return (uint32_t)(esp_timer_get_time() / 1000); }

void ahoy_random(void *to, size_t n) { esp_fill_random(to, n); }

static void sound(void *arg) {
    static int16_t mic[AHOY_FRAME], ear[AHOY_FRAME], bell[AHOY_FRAME];
    for (;;) {
        ahoy_hands h = {0};
        bool setup = false;
        board_hear(mic);
        board_hands(&h, &setup);
        if (setup) net_setup();
        ahoy_tick(&phone, &h, mic, ear, bell);
        board_play(ear, bell);
        board_show(&phone, net_state());
    }
}

void app_main(void) {
    char secret[33], name[32], app[32];
    store_start();
    if (!store_get("secret", secret, sizeof secret) || strlen(secret) != 32) {
        bootloader_random_enable(); // without it there is no real chance before the Wi-Fi is on
        ahoy_secret(secret);
        bootloader_random_disable();
        store_set("secret", secret);
    }
    if (!store_get("name", name, sizeof name)) strcpy(name, "Ahoy phone");
    snprintf(app, sizeof app, "ahoy-kit %.20s", esp_app_get_description()->version);
    ahoy_start(&phone, secret, name, app, board_speaker, true);
    board_start();
    net_start();
    xTaskCreatePinnedToCore(sound, "sound", 6144, NULL, 20, NULL, 1);
    net_run(&phone);
}
