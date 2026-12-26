# Things to try

A phone turns your voice into numbers, sends them to somebody, and turns them back into sound. These five projects show you how. Each one
stands by itself, so start with the one you like.

You need a [phone you built](hardware.md#pick-a-phone), or any Linux computer with a headset. For the last one, a computer without a headset
will do. You type the commands on the phone itself, and [this is how](any-computer.md#2-type-the-first-command).

| Project | Time | Extra parts |
|---|---|---|
| [See your voice as numbers](#see-your-voice-as-numbers) | 10 minutes | None |
| [Add a big button](#add-a-big-button) | 30 minutes | A button and two wires |
| [Build your own keypad](#build-your-own-keypad) | An afternoon | A Raspberry Pi Pico, a keypad, and nine wires |
| [Watch a call happen](#watch-a-call-happen) | 15 minutes | None |
| [Write your own phone](#write-your-own-phone) | As long as you like | None |

## See your voice as numbers

A microphone measures how the air moves, thousands of times a second. Each measurement is one number. That's all a computer knows about
your voice.

1. Put on the headset and type this. Speak after the beep.

   ```sh
   sudo ahoy sound --try
   ```

   You hear yourself, and you see ten of your numbers. A phone takes 8,000 of them every second.
2. Now take only 2,000 numbers a second. Say "sixty-six fish."

   ```sh
   sudo ahoy sound --try --samples 2000
   ```

   What happened to the S? An S is a fast movement of the air. To catch it, you have to measure more than twice as fast as it moves.
   Measured too slowly, it comes back as a different, lower noise. Engineers call that aliasing.
3. Go back to 8,000 numbers, but make each one less exact. With 16 bits a number has 65,536 steps. With four bits it has only 16.

   ```sh
   sudo ahoy sound --try --bits 4
   ```

   The hiss you hear is the difference between your voice and the closest step.
4. Try `--bits 1`. Now every number only says up or down. Can somebody else still understand what you said?

**A question for a science fair:** how few numbers does a voice need? Record ten words at each setting, and count how many of them your
family gets right.

## Add a big button

A phone doesn't need a screen, and it can do a lot without keys. On a Raspberry Pi you can wire up one button to call, answer, and hang up.

1. Turn the Raspberry Pi off and unplug it.
2. Get a push button, such as a big one from an arcade game, and two wires. Look at the row of pins that is closer to the middle of the
   Raspberry Pi, and count from the end without the USB sockets. The sixth pin is GPIO 17. Connect one side of the button to it, and the
   other side to the fifth pin, which is ground. [This map](https://pinout.xyz) shows all the pins.
3. Turn it on again. Open the settings with `sudo nano /etc/ahoy/box.conf`, and take away the `#` in front of `AHOY_BUTTON=17`. Then run
   `sudo systemctl restart ahoy-box`.

Press it once to call the first person in the crew, and twice for the second. When it rings, press it to answer. Press it again to hang up.

Keep the number pad plugged in, too. With only a button, the phone has no Help, and it can't call 911, not even over a
[phone line](lines.md#911) that can.

**What's going on?** The Raspberry Pi holds the pin at 3.3 volts. When you press, the button connects it to ground, and the voltage drops to
zero. A button bounces for a few thousandths of a second, like a ball, so Ahoy waits until it's still before it counts a press.

This is for a phone you made from a Raspberry Pi with [the guide for any Linux computer](any-computer.md). The sound board in the
[build guide](build.md) already has a button on this pin.

## Build your own keypad

Number pads for computers have 7, 8, and 9 at the top. Phones have 1, 2, and 3 there. With a Raspberry Pi Pico you can build a keypad that is
right for a phone. The Pico tells the computer that it's a USB number pad, so Ahoy doesn't need to know anything about it.

You need a Raspberry Pi Pico with its pins already soldered on (the shops call it "Pico H"), a keypad with twelve keys and seven pins, seven
wires, and a USB cable. Two more wires and a small switch make a hook.

1. Hold down the BOOTSEL button of the Pico while you plug it into your computer. A drive shows up. Copy
   [CircuitPython](https://circuitpython.org/board/raspberry_pi_pico/) onto it. The Pico starts again, and the drive is now called
   `CIRCUITPY`.
2. Download the [library bundle](https://circuitpython.org/libraries), and copy its folder `adafruit_hid` into the folder `lib` on that drive.
3. Copy [`code.py`](../examples/pico-keypad/code.py) onto the drive.
4. Connect the keypad: its four rows to GP2, GP3, GP4, and GP5, and its three columns to GP6, GP7, and GP8. The page of the shop shows which
   pin is which.
5. Plug the Pico into your phone. `sudo ahoy sound` now shows it under "Keypads." Hold `#` for a second to hang up.

Is a number wrong? Then two wires are swapped. Which two? The mix-up tells you.

**Add a hook.** A real phone knows when you pick it up. Connect a small switch to GP9 and ground, so that it closes when the handset is
lifted. The Pico then presses Enter when you pick up, and Backspace when you put the handset down.

**What's going on?** Twelve keys would need twelve wires and one more for ground. In a grid, each key sits where a row and a column cross,
and seven wires are enough. The Pico tries one row after the other and looks which column answers, about 50 times a second.

## Watch a call happen

1. Ask Ahoy to write down more, and start it again:

   ```sh
   echo AHOY_DEBUG=true | sudo tee -a /etc/ahoy/box.conf
   sudo systemctl restart ahoy-box
   ```

2. Open the log, and leave it open:

   ```sh
   sudo journalctl -fu ahoy-box
   ```

3. Call the phone from another room, or let somebody else do it.

Look for the word `did`. `did=ringing` is the bell, `did=digit` is a key, and `did=hang` is the end of the call. "The sound is on" shows
how many numbers a second your headset takes. "A hole in the sound" means that the computer was late with a few of them. What you say is
never in there. The [page about how it works](how-it-works.md#a-call) explains what else happens on the way.

When you're done, open the file with `sudo nano /etc/ahoy/box.conf` and take the line out, because the log also keeps the numbers you dial.
Then restart `ahoy-box` once more.

## Write your own phone

This one is a phone made of nothing but text. It's good for finding out how Ahoy talks to a phone, and you need no parts at all:

```sh
ahoy bridge --pretend --data /tmp/pretend --server https://your-ahoy.example.com
```

Type `lift` to pick it up, and look for the six numbers in the text. Type them in the Helm, and it's a phone in your home. Then type `3` to
call the third person in the crew, `talk 600` to hum into it, and `hang` to hang up.

If you know some Go, you can write a phone of your own. A phone tells Ahoy when somebody lifts it, dials, and hangs up, and it plays the
sound that comes back. [`line/line.go`](../line/line.go) describes that in about a hundred lines, and
[`line/simline`](../line/simline/simline.go) is the phone made of text. In another language, start with
[`protocol/protocol.go`](../protocol/protocol.go), which lists every message between a phone and the server.

Did you build something? [Show us](../CONTRIBUTING.md). Leave out names and addresses.
