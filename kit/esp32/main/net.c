// The Wi-Fi, and the connection to Ahoy with TLS.
//
// SPDX-License-Identifier: Apache-2.0
#include "net.h"
#include "store.h"

#include "esp_crt_bundle.h"
#include "esp_eth.h"
#include "esp_event.h"
#include "esp_log.h"
#include "esp_netif.h"
#include "esp_system.h"
#include "esp_tls.h"
#include "esp_wifi.h"
#include "freertos/FreeRTOS.h"
#include "freertos/event_groups.h"
#include "freertos/task.h"
#include "lwip/sockets.h"

#include <stdlib.h>
#include <string.h>

static const char *TAG = "net";

enum { ONLINE = 1 };
static EventGroupHandle_t bits;
static volatile bool wanted, in_setup; // the setup page
static volatile int why_not;           // the last trouble of the Wi-Fi

/* ---------- the network ---------- */

static void heard(void *arg, esp_event_base_t base, int32_t id, void *data) {
    if (base == IP_EVENT && (id == IP_EVENT_STA_GOT_IP || id == IP_EVENT_ETH_GOT_IP)) xEventGroupSetBits(bits, ONLINE);
#if !CONFIG_AHOY_BOARD_PRETEND
    if (base == WIFI_EVENT && id == WIFI_EVENT_STA_START && !in_setup) esp_wifi_connect();
    if (base == WIFI_EVENT && id == WIFI_EVENT_STA_DISCONNECTED) {
        why_not = ((wifi_event_sta_disconnected_t *)data)->reason;
        xEventGroupClearBits(bits, ONLINE);
        if (!in_setup) esp_wifi_connect(); // it takes a few seconds until it fails again, so this is no busy loop
    }
#endif
}

void net_start(void) {
    bits = xEventGroupCreate();
    ESP_ERROR_CHECK(esp_netif_init());
    ESP_ERROR_CHECK(esp_event_loop_create_default());
    ESP_ERROR_CHECK(esp_event_handler_register(ESP_EVENT_ANY_BASE, ESP_EVENT_ANY_ID, heard, NULL));
#if CONFIG_AHOY_BOARD_PRETEND
    esp_netif_config_t cfg = ESP_NETIF_DEFAULT_ETH();
    esp_netif_t *netif = esp_netif_new(&cfg);
    eth_mac_config_t mac = ETH_MAC_DEFAULT_CONFIG();
    eth_phy_config_t phy = ETH_PHY_DEFAULT_CONFIG();
    phy.autonego_timeout_ms = 100;
    esp_eth_config_t eth = ETH_DEFAULT_CONFIG(esp_eth_mac_new_openeth(&mac), esp_eth_phy_new_dp83848(&phy));
    esp_eth_handle_t handle;
    ESP_ERROR_CHECK(esp_eth_driver_install(&eth, &handle));
    ESP_ERROR_CHECK(esp_netif_attach(netif, esp_eth_new_netif_glue(handle)));
    ESP_ERROR_CHECK(esp_eth_start(handle));
#else
    esp_netif_create_default_wifi_sta();
    esp_netif_create_default_wifi_ap();
    wifi_init_config_t cfg = WIFI_INIT_CONFIG_DEFAULT();
    ESP_ERROR_CHECK(esp_wifi_init(&cfg));
    ESP_ERROR_CHECK(esp_wifi_set_storage(WIFI_STORAGE_RAM));
#endif
}

#if !CONFIG_AHOY_BOARD_PRETEND
static void join(const char *ssid) {
    wifi_config_t c = {.sta = {.scan_method = WIFI_ALL_CHANNEL_SCAN, .sort_method = WIFI_CONNECT_AP_BY_SIGNAL, .sae_pwe_h2e = WPA3_SAE_PWE_BOTH}};
    char pass[65];
    store_get("pass", pass, sizeof pass);
    memcpy(c.sta.ssid, ssid, strnlen(ssid, sizeof c.sta.ssid)); // 32 letters have no 0 at the end
    memcpy(c.sta.password, pass, strnlen(pass, sizeof c.sta.password));
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_STA));
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_STA, &c));
    ESP_ERROR_CHECK(esp_wifi_start());
    ESP_ERROR_CHECK(esp_wifi_set_ps(WIFI_PS_NONE)); // it has a cable, and a sleeping radio makes holes into a voice
}
#endif

void net_setup(void) { wanted = true; }

board_state net_state(void) {
    return in_setup ? BOARD_SETUP : bits && xEventGroupGetBits(bits) & ONLINE ? BOARD_CALLS : BOARD_NO_WIFI;
}

// setup lets somebody choose the Wi-Fi, and starts the phone again.
static void setup(void) {
    in_setup = true;
    setup_run();
    store_set("setup", "");
    esp_restart();
}

/* ---------- the connection ---------- */

typedef struct {
    esp_tls_t *tls;
    int fd;
    bool secure, better; // with TLS; and there is a better way than this one now
    ahoy_phone *phone;
} wire;

static int take(void *with, void *to, int most, int ms) {
    wire *w = with;
    if (wanted || (w->better && !atomic_load(&w->phone->busy))) return -1;
    if (!w->secure || esp_tls_get_bytes_avail(w->tls) <= 0) {
        fd_set r;
        struct timeval t = {.tv_usec = ms * 1000};
        FD_ZERO(&r);
        FD_SET(w->fd, &r);
        int n = select(w->fd + 1, &r, NULL, NULL, &t);
        if (n <= 0) return n < 0 ? -1 : 0;
    }
    int n = esp_tls_conn_read(w->tls, to, most);
    if (n == ESP_TLS_ERR_SSL_WANT_READ || n == ESP_TLS_ERR_SSL_WANT_WRITE) return 0;
    return n > 0 ? n : -1;
}

static int give(void *with, const void *from, int n) {
    wire *w = with;
    for (int sent = 0; sent < n;) {
        int m = esp_tls_conn_write(w->tls, (const char *)from + sent, n - sent);
        if (m <= 0) return -1; // also after ten seconds without a way: then a new connection is better
        sent += m;
    }
    return 0;
}

// is notes where this Ahoy is.
static void is(void *with, const char *state, const char *at, const char *near) {
    wire *w = with;
    ahoy_way way;
    if (!*at || !ahoy_find(at, "", "", 0, &way) || (w->secure && !way.tls)) return;
    store_set("at", at);
    if (!strcmp(state, "new")) return;
    if (*near) store_set("near", near);
    w->better = way.tls && !w->secure; // the first time it came without TLS. Once nobody is using it, it takes a way with
}

static bool reach(ahoy_phone *p, const ahoy_way *way, int ms, wire *w) {
    esp_tls_cfg_t cfg = {
        .timeout_ms = ms,
        .is_plain_tcp = !way->tls,
        .common_name = way->name,
        .crt_bundle_attach = esp_crt_bundle_attach,
    };
    *w = (wire){.tls = esp_tls_init(), .secure = way->tls, .phone = p};
    if (w->tls && esp_tls_conn_new_sync(way->host, strlen(way->host), way->port, &cfg, w->tls) == 1 && esp_tls_get_conn_sockfd(w->tls, &w->fd) == ESP_OK) {
        int now = 1;
        struct timeval most = {.tv_sec = 10};
        setsockopt(w->fd, IPPROTO_TCP, TCP_NODELAY, &now, sizeof now); // sound can't wait for company
        setsockopt(w->fd, SOL_SOCKET, SO_SNDTIMEO, &most, sizeof most);
        return true;
    }
    if (w->tls) esp_tls_conn_destroy(w->tls);
    return false;
}

// talk tries every way once. It is true when Ahoy was there for a while.
static bool talk(ahoy_phone *p) {
    char at[128], near[80], typed[80];
    ahoy_way way;
    store_get("at", at, sizeof at);
    store_get("near", near, sizeof near);
    store_get("typed", typed, sizeof typed);
    for (int n = 0; !wanted && ahoy_find(at, near, typed, n, &way); n++) {
        wire w;
        // The way at home answers at once, or we aren't at home.
        if (!reach(p, &way, strcmp(way.host, way.name) ? 3000 : 10000, &w)) {
            ESP_LOGW(TAG, "nobody answers at %s", way.host);
            continue;
        }
        uint32_t since = ahoy_ms();
        const char *why = ahoy_string(p, &(ahoy_wire){.with = &w, .read = take, .write = give, .is = is}, way.name);
        ESP_LOGW(TAG, "%s: %s", way.host, why);
        esp_tls_conn_destroy(w.tls);
        if (ahoy_ms() - since > 5000) return true;
    }
    return false;
}

void net_run(ahoy_phone *p) {
    char b[34];
#if !CONFIG_AHOY_BOARD_PRETEND
    if (store_get("setup", b, sizeof b) || !store_get("ssid", b, sizeof b)) setup();
    join(b);
    if (store_get("fresh", b, sizeof b)) { // somebody has just typed the password, and may have made a mistake
        for (int i = 0; i < 400 && !(xEventGroupGetBits(bits) & ONLINE); i++) vTaskDelay(pdMS_TO_TICKS(100));
        bool ok = xEventGroupGetBits(bits) & ONLINE;
        store_set("fresh", "");
        store_set("trouble", ok ? "" : why_not == WIFI_REASON_NO_AP_FOUND ? "gone" : "password");
        if (!ok) wanted = true;
    }
#else
    if (store_get("setup", b, sizeof b)) setup();
#endif
    for (int wait = 1;;) { // seconds
        if (wanted) {
            store_set("setup", "1");
            esp_restart();
        }
        if (!(xEventGroupWaitBits(bits, ONLINE, false, true, pdMS_TO_TICKS(1000)) & ONLINE)) continue;
        if (talk(p)) wait = 1;
        vTaskDelay(pdMS_TO_TICKS(wait * 1000));
        wait = wait < 8 ? 2 * wait : 15;
    }
}
