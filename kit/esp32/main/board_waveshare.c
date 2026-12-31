// The Waveshare ESP32-S3-AUDIO-Board with a small speaker and a 3x4 keypad: a phone that talks into the room. We use it to
// try the program before there is a board of our own.
//
// Its parts: ES8311 (sound out), ES7210 (microphones), TCA9555 (sixteen more pins), seven lights in a row (WS2812).
// The pins are from Waveshare's wiki and from the ESPHome page of this board. What the registers do is in the data sheets
// and in Espressif's drivers es8311 and es7210 (Apache-2.0, github.com/espressif/esp-bsp).
//
// SPDX-License-Identifier: Apache-2.0
#include "board.h"

#include "driver/gpio.h"
#include "driver/i2c_master.h"
#include "driver/i2s_std.h"
#include "driver/rmt_tx.h"
#include "esp_check.h"
#include "esp_log.h"
#include "esp_rom_sys.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

#include <math.h>
#include <stdlib.h>
#include <string.h>

static const char *TAG = "board";

const bool board_speaker = true;

enum { MCLK = 12, SCLK = 13, LRCK = 14, FROM_MICS = 15, TO_SPEAKER = 16, SCL = 10, SDA = 11, LIGHTS = 38, BOOT = 0 };

// The keypad sits on the connector for a display. Its rows are 123, 456, 789 and *0#.
static const gpio_num_t rows[4] = {6, 7, 8, 9}, cols[3] = {3, 4, 5};

// On the TCA9555, bits 8 to 15 are its second port.
enum { AMP = 1 << 8, TALK = 1 << 9, LOUDER = 1 << 10, SOFTER = 1 << 11 };

static i2c_master_dev_handle_t speaker, mics, pins;
static i2s_chan_handle_t out, in;
static rmt_channel_handle_t lights;
static rmt_encoder_handle_t bytes;
static int volume = 7; // 1 to 10

/* ---------- small talk with the chips ---------- */

static i2c_master_dev_handle_t chip(i2c_master_bus_handle_t bus, uint16_t address, const char *name) {
    i2c_master_dev_handle_t d;
    i2c_device_config_t c = {.dev_addr_length = I2C_ADDR_BIT_LEN_7, .device_address = address, .scl_speed_hz = 400000};
    if (i2c_master_probe(bus, address, 50) != ESP_OK) ESP_LOGE(TAG, "the %s doesn't answer. Is this the right board?", name);
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &c, &d));
    return d;
}

static void put(i2c_master_dev_handle_t d, const uint8_t (*all)[2], size_t n) {
    for (size_t i = 0; i < n; i++) ESP_ERROR_CHECK_WITHOUT_ABORT(i2c_master_transmit(d, all[i], 2, 50));
}

static void set_pins(uint8_t reg, uint16_t v) {
    uint8_t b[3] = {reg, (uint8_t)v, (uint8_t)(v >> 8)};
    ESP_ERROR_CHECK_WITHOUT_ABORT(i2c_master_transmit(pins, b, sizeof b, 50));
}

// 3 dB for each step. 0xBF is as loud as it was recorded.
static void set_volume(void) { put(speaker, (const uint8_t[][2]){{0x32, (uint8_t)(0xBF - (10 - volume) * 6)}}, 1); }

static void amplifier(bool on) {
    static int was = -1;
    if (was == on) return;
    set_pins(0x02, on ? AMP : 0);
    was = on;
}

/* ---------- the start ---------- */

static void start_sound(void) {
    // Everything runs with 8000 samples a second, like a telephone line, so nothing has to be converted. The clock is 512
    // times that, because both chips know that one.
    i2s_chan_config_t c = I2S_CHANNEL_DEFAULT_CONFIG(I2S_NUM_0, I2S_ROLE_MASTER);
    c.dma_desc_num = 3;
    c.dma_frame_num = AHOY_FRAME;
    c.auto_clear = true; // silence when we are late
    ESP_ERROR_CHECK(i2s_new_channel(&c, &out, &in));
    i2s_std_config_t s = {
        .clk_cfg = I2S_STD_CLK_DEFAULT_CONFIG(AHOY_RATE),
        .slot_cfg = I2S_STD_PHILIPS_SLOT_DEFAULT_CONFIG(I2S_DATA_BIT_WIDTH_16BIT, I2S_SLOT_MODE_STEREO),
        .gpio_cfg = {.mclk = MCLK, .bclk = SCLK, .ws = LRCK, .dout = TO_SPEAKER, .din = FROM_MICS},
    };
    s.clk_cfg.mclk_multiple = I2S_MCLK_MULTIPLE_512;
    ESP_ERROR_CHECK(i2s_channel_init_std_mode(out, &s));
    ESP_ERROR_CHECK(i2s_channel_init_std_mode(in, &s));
    ESP_ERROR_CHECK(i2s_channel_enable(out));
    ESP_ERROR_CHECK(i2s_channel_enable(in));

    static const uint8_t es8311[][2] = {
        {0x00, 0x1F}, {0x00, 0x00}, {0x00, 0x80}, // begin again, then power
        {0x01, 0x3F},                             // all clocks, from MCLK
        {0x02, 0x20}, {0x03, 0x10}, {0x04, 0x10}, {0x05, 0x00}, {0x06, 0x03}, {0x07, 0x00}, {0x08, 0xFF}, // MCLK is 512 times 8000
        {0x09, 0x0C}, {0x0A, 0x0C},               // I2S with 16 bits
        {0x0D, 0x01}, {0x0E, 0x02}, {0x12, 0x00}, {0x13, 0x10}, {0x1C, 0x6A}, {0x37, 0x08}, // the analog side, no equalizer
    };
    put(speaker, es8311, 1);
    vTaskDelay(pdMS_TO_TICKS(20));
    put(speaker, es8311 + 1, sizeof es8311 / 2 - 1);
    set_volume();

    static const uint8_t es7210[][2] = {
        {0x00, 0xFF}, {0x00, 0x32}, {0x09, 0x30}, {0x0A, 0x30}, // begin again
        {0x23, 0x2A}, {0x22, 0x0A}, {0x21, 0x2A}, {0x20, 0x0A}, // nothing below a voice
        {0x11, 0x60}, {0x12, 0x00},                             // I2S with 16 bits, microphones 1 and 2
        {0x40, 0xC3}, {0x41, 0x70}, {0x42, 0x70},               // power for the microphones
        {0x43, 0x1A}, {0x44, 0x1A}, {0x45, 0x10}, {0x46, 0x10}, // 30 dB louder
        {0x47, 0x08}, {0x48, 0x08}, {0x49, 0x08}, {0x4A, 0x08},
        {0x07, 0x20}, {0x02, 0x81}, {0x04, 0x02}, {0x05, 0x00}, // MCLK is 512 times 8000
        {0x06, 0x04}, {0x4B, 0x0F}, {0x4C, 0x0F}, {0x00, 0x71}, {0x00, 0x41},
    };
    put(mics, es7210, sizeof es7210 / 2);
}

void board_start(void) {
    i2c_master_bus_handle_t bus;
    i2c_master_bus_config_t c = {.i2c_port = I2C_NUM_0, .scl_io_num = SCL, .sda_io_num = SDA, .clk_source = I2C_CLK_SRC_DEFAULT, .glitch_ignore_cnt = 7, .flags.enable_internal_pullup = true};
    ESP_ERROR_CHECK(i2c_new_master_bus(&c, &bus));
    pins = chip(bus, 0x20, "TCA9555");
    speaker = chip(bus, 0x18, "ES8311");
    mics = chip(bus, 0x40, "ES7210");
    amplifier(false);
    set_pins(0x06, (uint16_t)~AMP); // only the amplifier is an output
    start_sound();

    gpio_config_t row = {.mode = GPIO_MODE_OUTPUT_OD}, col = {.mode = GPIO_MODE_INPUT, .pull_up_en = GPIO_PULLUP_ENABLE};
    for (int i = 0; i < 4; i++) row.pin_bit_mask |= 1ULL << rows[i];
    for (int i = 0; i < 3; i++) col.pin_bit_mask |= 1ULL << cols[i];
    col.pin_bit_mask |= 1ULL << BOOT;
    ESP_ERROR_CHECK(gpio_config(&row));
    ESP_ERROR_CHECK(gpio_config(&col));
    for (int i = 0; i < 4; i++) gpio_set_level(rows[i], 1);

    // A one is long and a zero is short, 10 million steps a second.
    rmt_tx_channel_config_t t = {.gpio_num = LIGHTS, .clk_src = RMT_CLK_SRC_DEFAULT, .resolution_hz = 10000000, .mem_block_symbols = 64, .trans_queue_depth = 2};
    rmt_bytes_encoder_config_t e = {
        .bit0 = {.level0 = 1, .duration0 = 3, .level1 = 0, .duration1 = 9},
        .bit1 = {.level0 = 1, .duration0 = 9, .level1 = 0, .duration1 = 3},
        .flags.msb_first = 1,
    };
    ESP_ERROR_CHECK(rmt_new_tx_channel(&t, &lights));
    ESP_ERROR_CHECK(rmt_new_bytes_encoder(&e, &bytes));
    ESP_ERROR_CHECK(rmt_enable(lights));
}

/* ---------- every 20 ms ---------- */

void board_hear(int16_t mic[AHOY_FRAME]) {
    static int16_t b[2 * AHOY_FRAME];
    size_t n = 0;
    if (i2s_channel_read(in, b, sizeof b, &n, 200) != ESP_OK || n != sizeof b) {
        memset(b, 0, sizeof b);
        ESP_LOGE(TAG, "no sound from the microphones");
    }
    for (int i = 0; i < AHOY_FRAME; i++) mic[i] = (int16_t)((b[2 * i] + b[2 * i + 1]) / 2);
}

void board_play(const int16_t ear[AHOY_FRAME], const int16_t bell[AHOY_FRAME]) {
    static int16_t b[2 * AHOY_FRAME];
    static int quiet;
    bool any = false;
    size_t n;
    for (int i = 0; i < AHOY_FRAME; i++) {
        int v = ear[i] + bell[i];
        v = v > 32767 ? 32767 : v < -32768 ? -32768 : v;
        b[2 * i] = b[2 * i + 1] = (int16_t)v;
        any |= abs(v) > 50;
    }
    quiet = any ? 0 : quiet + 1;
    amplifier(quiet < 150); // it hisses a little, so it sleeps when there is nothing to play
    i2s_channel_write(out, b, sizeof b, &n, 200);
}

void board_hands(ahoy_hands *h, bool *setup) {
    static int held;
    static uint16_t was;
    for (int r = 0; r < 4; r++) {
        gpio_set_level(rows[r], 0);
        esp_rom_delay_us(5);
        for (int c = 0; c < 3; c++) h->keys |= (uint16_t)(!gpio_get_level(cols[c]) << (3 * r + c));
        gpio_set_level(rows[r], 1);
        esp_rom_delay_us(5);
    }
    uint8_t reg = 0x00, b[2] = {0xFF, 0xFF};
    i2c_master_transmit_receive(pins, &reg, 1, b, 2, 20);
    uint16_t down = (uint16_t)~(b[0] | b[1] << 8) & (TALK | LOUDER | SOFTER), fresh = down & (uint16_t)~was;
    was = down;
    h->button = down & TALK;
    if (fresh & LOUDER && volume < 10) volume++, set_volume();
    if (fresh & SOFTER && volume > 1) volume--, set_volume();
    held = gpio_get_level(BOOT) ? 0 : held + 1;
    *setup = held == 250; // five seconds
}

void board_show(const ahoy_phone *p, board_state s) {
    enum { N = 7 };
    static uint8_t b[3 * N], shown[3 * N]; // green, red, blue
    static int at;
    if (++at % 2) return; // 25 pictures a second are enough
    float slow = .5f - .5f * cosf(3.14159f * (float)(ahoy_ms() % 2000) / 1000);
    uint8_t color[3] = {0, 0, 0};
    bool all = true, on = true;
    ahoy_look look = ahoy_looks(p);
#define COLOR(r, g, b) color[0] = (uint8_t)(g), color[1] = (uint8_t)(r), color[2] = (uint8_t)(b)
    // The same colors as on the Raspberry Pi, see internal/hat/lights.go.
    if (look == AHOY_RINGING) COLOR(0, 90, 0), on = ahoy_ms() % 400 < 200;
    else if (look == AHOY_UP) COLOR(0, 60, 0);
    else if (s == BOARD_SETUP) COLOR(70 * slow, 70 * slow, 70 * slow);
    else if (s == BOARD_NO_WIFI) COLOR(80 * slow, 30 * slow, 0), all = false;
    else if (look == AHOY_READY) COLOR(0, 8, 0), all = false;
    else COLOR(0, 0, 80 * slow), all = false;
    for (int i = 0; i < N; i++) memcpy(b + 3 * i, on && (all || i == N / 2) ? color : (uint8_t[3]){0}, 3);
    if (!memcmp(b, shown, sizeof b)) return;
    if (rmt_tx_wait_all_done(lights, 0) != ESP_OK) return;
    memcpy(shown, b, sizeof b);
    rmt_transmit(lights, bytes, shown, sizeof shown, &(rmt_transmit_config_t){0});
}
