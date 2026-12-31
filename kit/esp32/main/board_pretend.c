// No board at all: the emulated chip, whose hands, voice and ear are pretended. test/kit.test.mjs plays with it through the
// serial port.
//
// SPDX-License-Identifier: Apache-2.0
#include "board.h"
#include "net.h"
#include "pretend.h"
#include "store.h"

#include "driver/uart.h"
#include "esp_system.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

#include <stdio.h>
#include <string.h>

const bool board_speaker = false;

static void listen(void *arg) {
    char b[128];
    size_t n = 0;
    for (uint8_t c;;) {
        if (uart_read_bytes(UART_NUM_0, &c, 1, portMAX_DELAY) != 1) continue;
        if (c != '\n' && c != '\r') {
            if (n < sizeof b - 1) b[n++] = (char)c;
            continue;
        }
        b[n] = 0;
        n = 0;
        char what[8], value[80];
        if (sscanf(b, "set %7s %79s", what, value) == 2) store_set(what, value), printf("phone: %s is %s\n", what, value);
        else if (!strcmp(b, "setup")) net_setup();
        else pretend_do(b);
    }
}

void board_start(void) {
    char at[80];
    ESP_ERROR_CHECK(uart_driver_install(UART_NUM_0, 512, 0, 0, NULL, 0));
    xTaskCreate(listen, "listen", 4096, NULL, 5, NULL);
    printf("phone: starts\n");
    while (!store_get("typed", at, sizeof at)) vTaskDelay(pdMS_TO_TICKS(50));
}

void board_hear(int16_t mic[AHOY_FRAME]) {
    static TickType_t last;
    if (!last) last = xTaskGetTickCount();
    vTaskDelayUntil(&last, pdMS_TO_TICKS(20));
    pretend_mic(mic);
}

static int16_t ears[AHOY_FRAME], bells[AHOY_FRAME];

void board_play(const int16_t ear[AHOY_FRAME], const int16_t bell[AHOY_FRAME]) {
    memcpy(ears, ear, sizeof ears);
    memcpy(bells, bell, sizeof bells);
}

void board_hands(ahoy_hands *h, bool *setup) {
    pretend_hands(h);
    *setup = false;
}

void board_show(const ahoy_phone *p, board_state s) {
    static int was = -1;
    if (was != (int)s) printf("phone: %s\n", s == BOARD_SETUP ? "setup" : s == BOARD_NO_WIFI ? "no Wi-Fi" : "online");
    was = (int)s;
    pretend_look(p, ears, bells);
}
