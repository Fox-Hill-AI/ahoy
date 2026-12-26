// The page where somebody tells the phone about the Wi-Fi. For this the phone makes a Wi-Fi of its own, called "Ahoy phone",
// and whoever joins it gets the page by itself, as in a hotel.
//
// That Wi-Fi has no password, so whoever is close enough could listen while you type yours. It is there only when a phone
// is new, somebody holds its button for five seconds, or the password was wrong. A phone that was on a Wi-Fi
// before closes it after ten minutes.
//
// SPDX-License-Identifier: Apache-2.0
#include "net.h"
#include "store.h"

#include "esp_check.h"
#include "esp_http_server.h"
#include "esp_log.h"
#include "esp_netif.h"
#include "esp_timer.h"
#include "esp_wifi.h"
#include "freertos/FreeRTOS.h"
#include "freertos/semphr.h"
#include "freertos/task.h"
#include "lwip/sockets.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static const char *TAG = "setup";

extern const char page[] asm("_binary_setup_html_start");

static SemaphoreHandle_t filled;

/* ---------- the networks around here ---------- */

// quote adds a text in the form of JSON. Names of networks are bytes that a neighbor has chosen.
static size_t quote(char *to, size_t size, const char *s) {
    size_t n = 0;
    to[n++] = '"';
    for (; *s && n + 8 < size; s++) {
        if ((uint8_t)*s < ' ' || *s == '"' || *s == '\\') n += (size_t)snprintf(to + n, size - n, "\\u%04x", (uint8_t)*s);
        else to[n++] = *s;
    }
    to[n++] = '"';
    to[n] = 0;
    return n;
}

static esp_err_t send_text(httpd_req_t *r, const char *name, const char *value, const char *end) {
    char b[600];
    snprintf(b, sizeof b, "\"%s\":", name);
    size_t n = strlen(b);
    n += quote(b + n, sizeof b - n - 4, value);
    strcpy(b + n, end);
    return httpd_resp_sendstr_chunk(r, b);
}

static esp_err_t get_state(httpd_req_t *r) {
    char b[128];
    httpd_resp_set_type(r, "application/json");
    httpd_resp_set_hdr(r, "Cache-Control", "no-store");
    httpd_resp_sendstr_chunk(r, "{");
    static const char *const kept[] = {"trouble", "ssid", "typed", "name"}; // not the password
    for (int i = 0; i < 4; i++) {
        store_get(kept[i], b, sizeof b);
        send_text(r, kept[i], b, ",");
    }
    httpd_resp_sendstr_chunk(r, store_get("at", b, sizeof b) ? "\"ours\":true," : "\"ours\":false,");
    httpd_resp_sendstr_chunk(r, "\"nets\":[");
#if CONFIG_AHOY_BOARD_PRETEND
    httpd_resp_sendstr_chunk(r, "{\"name\":\"Harbor Street\",\"open\":false},{\"name\":\"<b>Pirates</b>\",\"open\":false},{\"name\":\"Library\",\"open\":true}");
#else
    uint16_t n = 20;
    wifi_ap_record_t *all = calloc(n, sizeof *all);
    if (all && esp_wifi_scan_start(NULL, true) == ESP_OK && esp_wifi_scan_get_ap_records(&n, all) == ESP_OK) {
        bool first = true;
        for (int i = 0; i < n; i++) { // the strongest comes first
            bool again = !all[i].ssid[0];
            for (int k = 0; k < i; k++) again |= !strcmp((char *)all[k].ssid, (char *)all[i].ssid);
            if (again) continue;
            httpd_resp_sendstr_chunk(r, first ? "{" : ",{");
            first = false;
            send_text(r, "name", (char *)all[i].ssid, all[i].authmode == WIFI_AUTH_OPEN ? ",\"open\":true}" : ",\"open\":false}");
        }
    }
    free(all);
#endif
    httpd_resp_sendstr_chunk(r, "]}");
    return httpd_resp_sendstr_chunk(r, NULL);
}

/* ---------- the page ---------- */

static esp_err_t get_page(httpd_req_t *r) {
    httpd_resp_set_type(r, "text/html; charset=utf-8");
    httpd_resp_set_hdr(r, "Cache-Control", "no-store");
    return httpd_resp_sendstr(r, page);
}

// field takes one field out of a form.
static bool field(const char *form, const char *name, char *to, size_t size) {
    size_t n = 0, len = strlen(name);
    *to = 0;
    for (const char *s = form; s; s = strchr(s, '&'), s = s ? s + 1 : NULL) {
        if (strncmp(s, name, len) || s[len] != '=') continue;
        for (s += len + 1; *s && *s != '&'; s++) {
            char c = *s;
            if (c == '+') {
                c = ' ';
            } else if (c == '%') {
                char hex[3] = {s[1], s[1] ? s[2] : 0, 0}, *end;
                c = (char)strtol(hex, &end, 16);
                if (end != hex + 2 || !c) return false;
                s += 2;
            }
            if (n + 1 >= size) return false;
            to[n++] = c;
        }
        break;
    }
    to[n] = 0;
    return true;
}

static esp_err_t post_page(httpd_req_t *r) {
    char form[800], ssid[33], pass[65], typed[80], name[32], other[4];
    ahoy_way way;
    int n = 0, got = 1;
    while (n < (int)sizeof form - 1 && n < (int)r->content_len && (got = httpd_req_recv(r, form + n, (size_t)((int)sizeof form - 1 - n))) > 0) n += got;
    form[n] = 0;
    const char *why = NULL;
    if (got <= 0 || r->content_len >= sizeof form) why = "That was too much for this small phone.";
    else if (!field(form, "ssid", ssid, sizeof ssid) || !*ssid) why = "Choose your Wi-Fi first.";
    else if (!field(form, "pass", pass, sizeof pass) || (*pass && strlen(pass) < 8)) why = "The password of a Wi-Fi has 8 to 63 letters.";
    else if (!field(form, "at", typed, sizeof typed) || (*typed && !ahoy_find("", "", typed, 0, &way))) why = "That address doesn't look right.";
    else if (!field(form, "name", name, sizeof name)) why = "That name is too long.";
    else if (!field(form, "other", other, sizeof other)) why = "That was too much for this small phone.";
    if (why) {
        httpd_resp_set_status(r, "400 Bad Request");
        return httpd_resp_sendstr(r, why);
    }
    char was[80], at[128];
    ahoy_way old = {0};
    store_get("typed", was, sizeof was);
    store_get("at", at, sizeof at);
    bool same = *typed && *at && ahoy_find(at, "", "", 0, &old) && !strcmp(old.name, way.name); // it has found that one already
    if (*other || (strcmp(was, typed) && !same)) { // another Ahoy, and it mustn't get the secret that opens the last one
        store_set("at", "");
        store_set("near", "");
        store_set("secret", "");
    } else if (strcmp(was, typed) && way.tls && way.port != old.port) { // the same one, with another port
        store_set("at", "");
        store_set("near", "");
    }
    store_set("ssid", ssid);
    store_set("pass", pass);
    store_set("typed", typed);
    store_set("name", *name ? name : "Ahoy phone");
    store_set("fresh", "1");
    store_set("trouble", "");
    ESP_LOGW(TAG, "somebody has filled in the page");
    httpd_resp_sendstr(r, "ok");
    xSemaphoreGive(filled);
    return ESP_OK;
}

// Whatever else somebody asks for, they get the page. That is how a phone or a computer notices that there is one.
static esp_err_t elsewhere(httpd_req_t *r, httpd_err_code_t err) {
    httpd_resp_set_status(r, "302 Found");
    httpd_resp_set_hdr(r, "Location", "http://192.168.4.1/");
    return httpd_resp_sendstr(r, "Here is the page of your Ahoy phone."); // an iPhone wants some words
}

/* ---------- every name leads here ---------- */

#if !CONFIG_AHOY_BOARD_PRETEND
static void names(void *arg) {
    int s = socket(AF_INET, SOCK_DGRAM, 0);
    struct sockaddr_in me = {.sin_family = AF_INET, .sin_port = htons(53), .sin_addr.s_addr = htonl(INADDR_ANY)}, who;
    if (s < 0 || bind(s, (struct sockaddr *)&me, sizeof me)) {
        ESP_LOGE(TAG, "no names");
        vTaskDelete(NULL);
    }
    for (uint8_t b[300];;) {
        socklen_t len = sizeof who;
        int n = recvfrom(s, b, 256, 0, (struct sockaddr *)&who, &len), at = 12;
        if (n < 17 || b[2] & 0x80 || b[4] || b[5] != 1) continue; // one question
        while (at < n && b[at]) at += b[at] + 1;
        at += 5; // the end of the name, the type and the class
        if (at > n) continue;
        bool address = b[at - 4] == 0 && b[at - 3] == 1;
        b[2] = 0x84 | (b[2] & 1), b[3] = 0x80; // an answer
        b[6] = 0, b[7] = address, memset(b + 8, 0, 4);
        if (address) {
            static const uint8_t here[] = {0xC0, 12, 0, 1, 0, 1, 0, 0, 0, 10, 0, 4, 192, 168, 4, 1};
            memcpy(b + at, here, sizeof here);
            at += sizeof here;
        }
        sendto(s, b, (size_t)at, 0, (struct sockaddr *)&who, len);
    }
}

static void wifi(void) {
    static const char url[] = "http://192.168.4.1/";
    wifi_config_t c = {.ap = {.ssid = "Ahoy phone", .max_connection = 4, .authmode = WIFI_AUTH_OPEN}};
    ESP_ERROR_CHECK(esp_wifi_set_mode(WIFI_MODE_APSTA)); // it has to look around, too
    ESP_ERROR_CHECK(esp_wifi_set_config(WIFI_IF_AP, &c));
    esp_netif_t *ap = esp_netif_get_handle_from_ifkey("WIFI_AP_DEF");
    esp_netif_dhcps_stop(ap);
    ESP_ERROR_CHECK_WITHOUT_ABORT(esp_netif_dhcps_option(ap, ESP_NETIF_OP_SET, ESP_NETIF_CAPTIVEPORTAL_URI, (void *)url, sizeof url - 1));
    esp_netif_dhcps_start(ap);
    ESP_ERROR_CHECK(esp_wifi_start());
    xTaskCreate(names, "names", 4096, NULL, 5, NULL);
}
#endif

void setup_run(void) {
    filled = xSemaphoreCreateBinary();
#if !CONFIG_AHOY_BOARD_PRETEND
    wifi();
#endif
    httpd_handle_t web;
    httpd_config_t c = HTTPD_DEFAULT_CONFIG();
    c.lru_purge_enable = true;
    c.max_open_sockets = 5; // of ten. The server needs three for itself, and the names one
    c.stack_size = 8192;
    ESP_ERROR_CHECK(httpd_start(&web, &c));
    httpd_register_uri_handler(web, &(httpd_uri_t){.uri = "/", .method = HTTP_GET, .handler = get_page});
    httpd_register_uri_handler(web, &(httpd_uri_t){.uri = "/state", .method = HTTP_GET, .handler = get_state});
    httpd_register_uri_handler(web, &(httpd_uri_t){.uri = "/", .method = HTTP_POST, .handler = post_page});
    httpd_register_err_handler(web, HTTPD_404_NOT_FOUND, elsewhere);
    // A phone that knows its Ahoy, or at least a Wi-Fi that works, goes back to it when nobody comes. A new one waits.
    char ssid[34], at[128], trouble[16];
    bool back = store_get("ssid", ssid, sizeof ssid) && (store_get("at", at, sizeof at) || !store_get("trouble", trouble, sizeof trouble));
    xSemaphoreTake(filled, back ? pdMS_TO_TICKS(10 * 60 * 1000) : portMAX_DELAY);
    vTaskDelay(pdMS_TO_TICKS(1500)); // for the answer to arrive
}
