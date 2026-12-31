// SPDX-License-Identifier: Apache-2.0
#include "store.h"

#include "esp_check.h"
#include "nvs.h"
#include "nvs_flash.h"

#include <string.h>

static nvs_handle_t nvs;

void store_start(void) {
    esp_err_t err = nvs_flash_init();
    if (err == ESP_ERR_NVS_NO_FREE_PAGES || err == ESP_ERR_NVS_NEW_VERSION_FOUND) {
        ESP_ERROR_CHECK(nvs_flash_erase());
        err = nvs_flash_init();
    }
    ESP_ERROR_CHECK(err);
    ESP_ERROR_CHECK(nvs_open("ahoy", NVS_READWRITE, &nvs));
}

bool store_get(const char *what, char *to, size_t size) {
    *to = 0;
    if (nvs_get_str(nvs, what, to, &size) != ESP_OK) *to = 0;
    return *to;
}

void store_set(const char *what, const char *value) {
    char was[128];
    if ((store_get(what, was, sizeof was) || !*value) && !strcmp(was, value)) return;
    ESP_ERROR_CHECK_WITHOUT_ABORT(nvs_set_str(nvs, what, value));
    ESP_ERROR_CHECK_WITHOUT_ABORT(nvs_commit(nvs));
}
