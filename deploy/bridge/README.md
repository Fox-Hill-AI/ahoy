# Ahoy Bridge: the box

An Ahoy Bridge is a Raspberry Pi (3B, 3B+, 4B or 5, "Raspberry Pi OS Lite (64-bit)") with a Grandstream HT801 V2 phone
adapter on a short network cable. An old home phone plugs into the adapter. **Nobody has built one yet.** Everything here
was tried with simulated adapters on a PC, never on a Raspberry Pi or with a real adapter.

| | |
|---|---|
| `bundle.sh OUT` | builds `ahoy-card.zip` for the memory card and `linetest.exe` for a Windows PC |
| `vendor-data` | the system runs this once, at the first start after the card was written |
| `install.sh`, `files/` | turn the system into an Ahoy Bridge; can be run again at any time |
| `linetest/` | tries out a phone and its adapter without any calling service |

## Write a card

1. In Raspberry Pi Imager 2 choose the board, "Raspberry Pi OS (other)", "Raspberry Pi OS Lite (64-bit)" and the card.
   Choose the capital city (that sets the country for the Wi-Fi) and fill in a user name with a password, the Wi-Fi name
   (SSID) and its password. Pick the system from Imager's own list: with a downloaded
   file it leaves all of this out.
2. Put the card in again. Unpack `ahoy-card.zip` onto the drive called `bootfs`, so that `ahoy` and `vendor-data` lie
   next to `config.txt`.
3. Put the card in the box and give it power, and give power to the adapter only when the light blinks blue, or after ten
   minutes: the adapter asks for its settings when it starts. The box installs itself and restarts once.
   `ahoy/install-log.txt` on the card says how it went. The system looks for `vendor-data` only the very first time it
   starts, so after a mistake write the card again.

If a system is running already: copy the folder `ahoy` to it and run `sudo sh ahoy/install.sh`, then restart.

These files on the card are for people. The box reads the first three each time it starts:

| | |
|---|---|
| `ahoy.txt` | the address of the family's Ahoy server. While it is missing, the box is a line test: it tries out the phone and can't call anybody |
| `phone.txt` | what the old phone needs: a harder ring, or dialing first. `linetest.exe` reads the same file next to itself |
| `wifi.txt` | another Wi-Fi. The box forgets the password in it as soon as it has read it |
| `ahoy/install-log.txt` | how the installation went |

## How it hangs together

- The box is `10.77.0.1` on the cable. It gives the adapter its address (DHCP) and its settings (`cfg<mac>.xml` over
  HTTP or HTTPS) every time the adapter starts, and it is the adapter's phone server (SIP). The code is in
  `internal/ata`. Nothing is forwarded between the cable and the home network. If the box is plugged into the home router
  by mistake, it notices the router and stays silent, and the light shows trouble.
- The adapter calls the box when the handset goes up, so every tone and prompt comes from us.
- `ahoy-bridge.service` runs `files/start` as the user `ahoy`, with only two extra rights: low port numbers, and looking
  for other networks on the cable. `start` picks `ahoy bridge` or `linetest`. Both keep the adapter's passwords in
  `/var/lib/ahoy/adapters.json`, so changing from one to the other needs nothing new on the adapter.
- The light on the front is a KY-016 module on the pins 9, 11, 13 and 15. See `internal/light`.

## Way out if a phone's digits don't arrive

With `DialFirst` (`dial first = yes` in `phone.txt`) the adapter plays its own dial tone, collects the number itself and then calls
the box. The program sees the same events: lift, then the digits.

## To be confirmed on a real HT801 V2

The setting numbers marked `*` in `internal/ata/settings.go` come from lists for the older model. The first thing to
check is `P20521` (rotary dialing). Then: does a new adapter take the address in DHCP option 66 while its web password
is still the one on the sticker? Do rotary digits arrive during a call? Which ring power moves an old bell?
