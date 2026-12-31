# Things to try

Can a phone find Dad if he leaves the app closed? Can you make a keypad from seven wires?
Pick one experiment. You can do the first one in a browser.

| Project | Allow | What you need |
|---|---|---|
| [Call Dad two ways](#call-dad-two-ways) | Five minutes | The demo |
| [See your voice as numbers](#see-your-voice-as-numbers) | 10 minutes | A Linux phone with a microphone |
| [Add a big button](#add-a-big-button) | 30 minutes | A Pi with a free GPIO pin, a button, and two wires |
| [Build your own keypad](#build-your-own-keypad) | An afternoon | A Pico, a keypad, and seven wires |
| [Watch a call happen](#watch-a-call-happen) | 15 minutes | A test phone you can restart |
| [Write your own phone](#write-your-own-phone) | As long as you like | Ahoy on a computer |

## Call Dad two ways

[Run the demo](../README.md#try-it-on-your-computer). All the people and calls are pretend.

1. On Juniper’s phone, tap **Dad**, then **Call Dad**. Answer on Dad’s phone. Hang up.
2. Call Dad again. This time let it ring. After 15 seconds, look at Juniper’s screen.
   It should say **Ringing by phone**. Is it still Dad’s flag?
3. Hang up. On Dad’s phone, open **Settings → Manage home phone**. Find Dad in Juniper’s speed dials.
   Look at the two ways she can reach him.

Try one more call. Hang up before 15 seconds. What happens to the second call?
[See how a real Pi chooses where to ring](routing.md).

## See your voice as numbers

A microphone measures how the air moves. Ahoy uses 8,000 measurements for each second of a call.
[Open a terminal on your phone](any-computer.md#2-type-the-first-command). Start at a low volume.

1. Speak after the beep. You’ll hear what you said and see a few of the numbers.

   ```sh
   sudo ahoy sound --try
   ```

2. Try 2,000 samples a second. Say “sixty-six fish.”

   ```sh
   sudo ahoy sound --try --samples 2000
   ```

   Listen to the S. When you sample too slowly, a high sound can come back as a lower one. That’s called aliasing.
3. Go back to 8,000 samples a second. Change the precision of each one. With 16 bits, a sample has 65,536 possible values.
   With four bits, it has 16.

   ```sh
   sudo ahoy sound --try --bits 4
   ```

4. Try `--bits 1`. Now each sample has two possible values. Can somebody else still understand you?

For a science fair, make a list of 10 words. Say them in a different order at each setting.
Ask a listener to write down what they hear. Compare the scores.

## Add a big button

This project is for a [Pi with USB sound](any-computer.md). The [ReSpeaker build](build.md)
already has a button on GPIO 17. Leave that pin alone if a board uses it.

1. Shut down the Pi and unplug its power. Ask a grown-up to check the wiring.
2. Find **physical pin 11** (GPIO 17) and **physical pin 9** (ground) on the
   [40-pin header](https://www.raspberrypi.com/documentation/computers/raspberry-pi.html#gpio).
   Connect a normally open, momentary button between them. Use only the switch contacts.
   Keep it away from the power pins.
3. Turn the Pi back on. Open `sudo nano /etc/ahoy/box.conf`. Remove the `#` before `AHOY_BUTTON=17`.
   Save the file and run `sudo systemctl restart ahoy-box`.

Press once for the first person or twice for the second. Pause to call.
Press once to answer a ringing phone or to hang up during a call.

The pin normally reads high. Pressing the button connects it to ground.
The contacts can bounce for a few milliseconds. Ahoy waits for them to settle before counting a press.

Keep the keypad. The button alone can’t dial Help or [an emergency number](lines.md#911).

## Build your own keypad

Computer number pads put 7, 8, and 9 on top. A phone puts 1, 2, and 3 there.
A Raspberry Pi Pico can read a telephone keypad and send the right USB keys to Ahoy.

Use a **Pico H** with headers, a passive 12-key matrix keypad with seven pins, seven jumper wires,
and a USB data cable. A hook switch takes two more wires.

1. Hold **BOOTSEL** while you plug the Pico into your computer.
   Copy the [CircuitPython file for the Pico](https://circuitpython.org/board/raspberry_pi_pico/) onto its drive.
   It restarts with a drive called `CIRCUITPY`.
2. Download the [library bundle](https://circuitpython.org/libraries) for that version.
   Copy `adafruit_hid` into `CIRCUITPY/lib`. Copy [code.py](../examples/pico-keypad/code.py) to the top level of `CIRCUITPY`.
3. Eject and unplug the Pico. Check your keypad’s diagram and the [Pico pinout](https://datasheets.raspberrypi.com/pico/Pico-R3-A4-Pinout.pdf).
   Connect the rows to GP2, GP3, GP4, and GP5 from top to bottom. Connect the columns to GP6, GP7, and GP8.
4. Plug the Pico into the Linux phone. Run `sudo ahoy sound` and look under **Keypads**.
   Check the keys in a text editor on a separate computer before using them to call anyone.
   Hold `#` for a second to hang up.

Twelve keys need only seven wires because each key connects one row to one column.
If a whole row or column is out of place, unplug the Pico and check those wires.

**Add a hook.** With the Pico unplugged, connect a switch between GP9 and ground.
It should close when you lift the handset. The Pico sends Enter when you pick up and Backspace when you hang up.

## Watch a call happen

Use a test home with made-up names, no real phone line, and nobody on a call.
Debug logs can include dialed digits. Keep them private.

1. Open `sudo nano /etc/ahoy/box.conf`. Note the old value of `AHOY_DEBUG` if present.
   Set `AHOY_DEBUG=true` and save the file.
2. Restart the phone and watch its log.

   ```sh
   sudo systemctl restart ahoy-box
   sudo journalctl -fu ahoy-box
   ```

3. Call from the web app. Answer on the Pi, then hang up. Look for `did=ringing`, `did=digit`,
   and `did=hang`. Compare the order with [what happens during a call](how-it-works.md#a-call).
4. Press Ctrl+C. Put the old setting back or remove the line you added. Restart `ahoy-box` again.

## Write your own phone

Start with a [local development server](../CONTRIBUTING.md#run-a-development-server).
The second command in that guide runs a simulated handset in a terminal.

Type `lift`. Enter the six digits in the Helm to pair the handset. Type `1` to call the first person,
`talk 600` to hum at 600 Hz, and `hang` to hang up.

To make a phone of your own, start with [one page of Python](make-a-phone.md). The same guide explains the few messages
a phone sends, so you can use any language or chip. In Go, you can also read [the interface](../line/line.go) and
[the simulated phone](../line/simline/simline.go).

[Show us what you made](../CONTRIBUTING.md). Leave out names, addresses, and phone numbers.
