# SPDX-License-Identifier: Apache-2.0
set(kit ../..)
if(CONFIG_AHOY_BOARD_PRETEND)
    set(board board_pretend.c ${kit}/pretend/pretend.c)
else()
    set(board board_waveshare.c)
endif()
idf_component_register(
    SRCS main.c net.c setup.c store.c ${board} ${kit}/core/phone.c ${kit}/core/sound.c ${kit}/core/wire.c
    INCLUDE_DIRS . ${kit}/core ${kit}/pretend
    EMBED_TXTFILES setup.html
    PRIV_REQUIRES bootloader_support esp_app_format esp-tls esp_driver_gpio esp_driver_i2c esp_driver_i2s esp_driver_rmt esp_driver_uart esp_eth
                  esp_http_server esp_netif esp_timer esp_wifi mbedtls nvs_flash)
