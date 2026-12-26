package hat

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

// What the kernel says on some computers that people have.
const (
	piCards = ` 0 [Headphones     ]: bcm2835_headpho - bcm2835 Headphones
                      bcm2835 Headphones
 1 [vc4hdmi        ]: vc4-hdmi - vc4-hdmi
                      vc4-hdmi
`
	piParts = `00-00: bcm2835 Headphones : bcm2835 Headphones : playback 8
01-00: MAI PCM i2s-hifi-0 : MAI PCM i2s-hifi-0 : playback 1
`
	dongleCard = ` 2 [Device         ]: USB-Audio - USB PnP Sound Device
                      C-Media Electronics Inc. USB PnP Sound Device at usb-3f980000.usb-1.2, full spe
`
	donglePart = "02-00: USB Audio : USB Audio : playback 1 : capture 1\n"
	webcamCard = ` 3 [C270           ]: USB-Audio - C270 HD WEBCAM
                      Logitech C270 HD WEBCAM at usb-0000:00:14.0-3, high speed
`
	webcamPart = "03-00: USB Audio : USB Audio : capture 1\n"
	boardCard  = ` 4 [seeed2micvoicec]: simple-card - seeed2micvoicec
                      seeed2micvoicec
`
	boardPart = "04-00: 3f203000.i2s-tlv320aic3x-hifi tlv320aic3x-hifi-0 : : playback 1 : capture 1\n"
	pcCards   = ` 0 [PCH            ]: HDA-Intel - HDA Intel PCH
                      HDA Intel PCH at 0xf7d10000 irq 31
`
	pcParts = `00-00: ALC892 Analog : ALC892 Analog : playback 1 : capture 1
00-02: ALC892 Alt Analog : ALC892 Alt Analog : capture 1
00-03: HDMI 0 : HDMI 0 : playback 1
`
)

func TestChoose(t *testing.T) {
	for _, x := range []struct {
		name         string
		cards, parts string
		want         Config
		play, listen string // or, without them, what is wrong
		wrong        string
	}{
		{"a dongle in a Raspberry Pi", piCards + dongleCard, piParts + donglePart, Config{Any: true}, "2D0p", "2D0c", ""},
		{"a speaker in its round socket and the microphone of a webcam", piCards + webcamCard, piParts + webcamPart, Config{Any: true}, "0D0p", "3D0c", ""},
		{"a PC", pcCards, pcParts, Config{Any: true}, "0D0p", "0D0c", ""},
		{"a PC with a dongle", pcCards + dongleCard, pcParts + donglePart, Config{Any: true}, "2D0p", "2D0c", ""},
		{"a PC with a webcam keeps to its own sound card", pcCards + webcamCard, pcParts + webcamPart, Config{Any: true}, "0D0p", "0D0c", ""},
		{"and the webcam by name", pcCards + webcamCard, pcParts + webcamPart, Config{Any: true, Mic: "webcam"}, "0D0p", "3D0c", ""},
		{"a name that fits two, and only one can play", webcamCard + dongleCard, webcamPart + donglePart, Config{Any: true, Sound: "USB"}, "2D0p", "2D0c", ""},
		{"by its short name", pcCards + dongleCard, pcParts + donglePart, Config{Any: true, Sound: "pch"}, "0D0p", "0D0c", ""},
		{"a certain part, even that of a screen", pcCards, pcParts, Config{Any: true, Sound: "PCH:3", Mic: "PCH"}, "0D3p", "0D0c", ""},
		{"the board", piCards + dongleCard + boardCard, piParts + donglePart + boardPart, Config{}, "4D0p", "4D0c", ""},
		{"the board, when anything will do", piCards + dongleCard + boardCard, piParts + donglePart + boardPart, Config{Any: true}, "4D0p", "4D0c", ""},
		{"no board", piCards + dongleCard, piParts + donglePart, Config{}, "", "", "no 2-Mics Pi HAT, only Headphones, vc4hdmi, Device"},
		{"no microphone", piCards, piParts, Config{Any: true}, "", "", "no sound card with a microphone, only Headphones, vc4hdmi"},
		{"only a webcam", webcamCard, webcamPart, Config{Any: true}, "", "", "no sound card with a speaker, only C270"},
		{"a wrong name", pcCards, pcParts, Config{Any: true, Sound: "Jabra"}, "", "", `no sound card called "Jabra", only PCH`},
		{"the wrong way round", pcCards + webcamCard, pcParts + webcamPart, Config{Any: true, Sound: "C270"}, "", "", "the sound card C270 has no speaker"},
		{"nothing at all", "--- no soundcards ---\n", "", Config{Any: true}, "", "", "this computer has no sound card"},
	} {
		at, err := choose(x.want, list(x.cards, x.parts, func(n string) bool { return n == "2" || n == "3" }))
		switch {
		case err != nil && err.Error() != x.wrong:
			t.Errorf("%s: %v", x.name, err)
		case err != nil:
		case at.speaker.path("p") != "/dev/snd/pcmC"+x.play || at.mic.path("c") != "/dev/snd/pcmC"+x.listen:
			t.Errorf("%s: %s and %s", x.name, at.speaker.path("p"), at.mic.path("c"))
		}
	}
	if c := list(dongleCard, donglePart, func(string) bool { return true })[0]; c.Name != "USB PnP Sound Device" || c.ID != "Device" {
		t.Errorf("%+v", c)
	}
}

func TestForm(t *testing.T) {
	for _, f := range forms {
		for _, v := range []float64{0, .5, -.5, 1, -1, .001, 2, -2} {
			b := []byte{9, 9, 9, 0xaa, 9}
			f.put(b, v)
			want := max(-1, min(1, v))
			if got := f.get(b); math.Abs(got-want) > 1./30000 {
				t.Errorf("%+v: %g came back as %g", f, v, got)
			}
			if b[f.bytes] == 0 && f.bytes < 4 {
				t.Errorf("%+v writes too far", f)
			}
		}
		for _, channels := range []int{1, 2, 6} {
			b, back := make([]byte, 3*channels*f.bytes), make([]float64, 3)
			f.spread([]float64{.25, -.25, .75}, b, channels)
			f.gather(b, channels, back)
			if math.Abs(back[0]-.25)+math.Abs(back[1]+.25)+math.Abs(back[2]-.75) > .001 {
				t.Errorf("%+v with %d channels: %v", f, channels, back)
			}
		}
	}
	// Some cards leave rubbish above the 24 bits that count.
	if got := (form{6, 4, 24}).get([]byte{0, 0, 0x40, 0x7f}); got != .5 {
		t.Errorf("%g, not a half", got)
	}
}

func TestTune(t *testing.T) {
	number := func(name string, most int, lo, hi float64) control {
		return control{name: name, max: most, db: lo != hi, lo: lo, hi: hi}
	}
	yes := func(name string) control { return control{name: name, yes: true, max: 1} }
	for _, x := range []struct {
		name string
		all  []control
		s    settings
		want string // everything that is set, in order
	}{
		{"a dongle", []control{
			yes("Mic Playback Switch"), number("Mic Playback Volume", 32, -23, 8), yes("Speaker Playback Switch"), number("Speaker Playback Volume", 37, -37, 0),
			yes("Mic Capture Switch"), number("Mic Capture Volume", 35, -12, 23), yes("Auto Gain Control"),
		}, settings{Volume: 6, Microphone: 6}, "Mic Playback Switch 0, Speaker Playback Switch 1, Speaker Playback Volume 25, Mic Capture Switch 1, Mic Capture Volume 23, Auto Gain Control 0"},
		{"a PC", []control{
			number("Line Out Playback Volume", 31, -46.5, 0), number("Headphone Playback Volume", 87, -65.25, 0), yes("Headphone Playback Switch"), number("Mic Boost Volume", 3, 0, 30),
			yes("Loopback Mixing"), yes("Line Playback Switch"), number("Line Playback Volume", 31, -34.5, 12), yes("Beep Playback Switch"), number("Beep Playback Volume", 1, 0, 0), number("Capture Volume", 46, -16, 30), yes("Capture Switch"),
			number("Master Playback Volume", 87, -65.25, 0), yes("Master Playback Switch"), number("PCM Playback Volume", 255, -51, 0),
		}, settings{Volume: 10, Microphone: 10}, "Line Out Playback Volume 31, Headphone Playback Volume 87, Headphone Playback Switch 1, Line Playback Switch 0, Capture Volume 46, Capture Switch 1, Master Playback Volume 87, Master Playback Switch 1, PCM Playback Volume 255"},
		{"one that can be turned down a lot", []control{number("Master Playback Volume", 74, -74, 0), number("Capture Volume", 74, -74, 0)},
			settings{Volume: 6, Microphone: 6}, "Master Playback Volume 62, Capture Volume 62"},
		{"quieter, on the control that counts for everything", []control{
			number("Headphone Playback Volume", 87, -65.25, 0), number("Master Playback Volume", 87, -65.25, 0), number("PCM Playback Volume", 255, -51, 0),
		}, settings{Volume: 2, Microphone: 6}, "Headphone Playback Volume 87, Master Playback Volume 55, PCM Playback Volume 255"},
		{"a card that can also make things louder than they are", []control{number("PCM Playback Volume", 100, -80, 20)}, settings{Volume: 10}, "PCM Playback Volume 80"},
		{"a card without decibels, and with a name of its own", []control{{name: "Digital Playback Volume", min: 0, max: 200}}, settings{Volume: 5}, "Digital Playback Volume 100"},
		{"a card without anything", nil, settings{}, ""},
		{"one volume for the speaker and one for the headphones, and nothing before them", []control{
			number("Speaker Playback Volume", 100, -100, 0), number("Headphone Playback Volume", 100, -100, 0),
		}, settings{Volume: 1}, "Speaker Playback Volume 73, Headphone Playback Volume 73"},
		{"the chip of many boards for the Raspberry Pi", []control{
			number("Playback Volume", 255, -127.5, 0), number("Headphone Playback Volume", 127, -121, 6), number("Speaker Playback Volume", 127, -121, 6), yes("Left Output Mixer PCM Playback Switch"),
		}, settings{Volume: 1}, "Playback Volume 201, Headphone Playback Volume 121, Speaker Playback Volume 121, Left Output Mixer PCM Playback Switch 1"},
		{"a sound card for music", []control{
			yes("Direct Monitor Playback Switch"), yes("Mute Playback Switch"), yes("Dim Playback Switch"), number("Line 01 (Monitor L) Playback Volume", 127, -127, 0), number("Line 02 (Monitor R) Playback Volume", 127, -127, 0),
			yes("Line In 1 Phantom Power Capture Switch"), yes("Line In 1 Air Capture Switch"), yes("Line In 1 Pad Capture Switch"),
		}, settings{Volume: 10}, "Direct Monitor Playback Switch 0, Mute Playback Switch 0, Dim Playback Switch 0, Line 01 (Monitor L) Playback Volume 127, Line 02 (Monitor R) Playback Volume 127"},
		{"one that can play what it hears", []control{
			number("Master Playback Volume", 127, -60, 0), yes("Analog Input Monitor Playback Switch"), number("Analog Input Monitor Playback Volume", 2, -12, 0),
		}, settings{Volume: 10}, "Master Playback Volume 127, Analog Input Monitor Playback Switch 0"},
	} {
		set := tune(x.all, x.s)
		var got []string
		for i, c := range x.all {
			if v, ok := set[i]; ok {
				got = append(got, fmt.Sprint(c.name, " ", v))
			}
		}
		if s := strings.Join(got, ", "); s != x.want {
			t.Errorf("%s:\n got %s\nwant %s", x.name, s, x.want)
		}
	}
}
