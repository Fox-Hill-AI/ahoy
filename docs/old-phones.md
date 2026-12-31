# Use a cell phone, tablet, or laptop

Dad can answer the kitchen phone from his cell. A kid can use an old tablet as a second phone.
Both use the same Ahoy web app. Allow about ten minutes to connect a device and make a call.

> [!WARNING]
> Keep a working phone for emergencies. Ahoy can’t call 911 on its own.
> [Read what a phone line changes](lines.md#911) before relying on one.

## What you need

- Your family’s secure Ahoy address, starting with `https://`. At home, [ahoy.local](http://ahoy.local)
  links to it. If another family invited you, start with their link.
- A current browser, microphone, speaker, and a network connection. A kid’s old phone can use WiFi.
- A captain with access to the Helm. For the first captain, [finish setup on the Pi](parents.md#set-it-up-together) first.

## 1. Clean it up

Update the device and browser. On a kid’s device, remove accounts and apps they don’t need.
Ahoy controls calls made through Ahoy. Other apps keep their own settings.

Check the battery before reusing an old device. Stop using or charging it if the case bulges.
Keep it away from kids and follow the [EPA’s guidance on damaged batteries](https://www.epa.gov/recycle/frequent-questions-lithium-ion-batteries).

## 2. Connect it

Open your family’s secure address on the new device. Use a regular browser window so the phone stays paired.

- **iPhone or iPad.** Open the address in Safari. Tap **Share → Add to Home Screen**. Open Ahoy from the new icon.
  [Web notifications need a Home Screen app on iOS or iPadOS 16.4 or later](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/).
- **Android.** Open the address in Chrome. You can [install the web app](https://support.google.com/chrome/answer/9658361?co=GENIE.Platform%3DAndroid&hl=en) from its menu.
- **Laptop.** Open the address in a browser. Chromium is the browser used in the automated call tests.

If the app already shows the right person, go on to step 3. Otherwise, pair this device with that person.

1. On the new device, tap **Show the numbers**.
2. On a captain’s phone, open the person’s page in the Helm. For your own phone, open **Settings** and tap your name under **Grown-ups at the Helm**.
3. Choose **Set up a phone** or **Add another phone**. Pick **Six numbers**.
4. Type the six digits from the new device. Tap **Next**. Check the device and person before tapping **Yes, add it**.
5. On a kid’s first phone, pick a flag and tap **That’s my flag**. Allow the microphone.

You can also scan the code on the captain’s screen with the new phone. Open the link and tap **Yes, set it up**.
A pairing link gives the device access as that person. Keep it private.

## 3. Let it ring

Open Ahoy and tap **Switch on** if prompted. Call the new device from another room.
Answer and check that you hear each other. A tablet left open on the counter can ring out loud.

For a call when the app is closed, turn on notifications and accept the browser’s request.

| On this phone | Where to look |
|---|---|
| A captain’s phone | **Settings → This phone → Notifications** |
| A kid’s or guest’s phone | **You → This device → Tell me when Ahoy is closed** |

Lock the screen and call again. A browser notification can be delayed or silenced.
If you want Dad’s regular phone to ring when he misses the app, [use the same flag for both](routing.md).

## 4. Keep it on Ahoy

On a shared tablet, **Keep the screen on** asks the device to stay awake while Ahoy is open.
The device can still turn off its screen to save power.

To keep a kid in one app, follow the device maker’s instructions for
[Android app pinning](https://support.google.com/android/answer/9455138) or
[Guided Access on iPhone and iPad](https://support.apple.com/en-us/111795).
Apple says emergency services and Crash Detection are unavailable during Guided Access. End the session to use them.

## If something doesn’t work

| What happens | What to try |
|---|---|
| It asks to pair again | Open the same app icon or browser you paired. If you cleared its data, pair it again. Remove any old device you no longer use. |
| The phone stays quiet | Check the volume, network, notification permission, and Focus or Do Not Disturb. Try with the app open. |
| The other person can’t hear you | Check the microphone permission for the secure address. Try again with headphones. |
| The app asks for HTTPS | Open the address that starts with `https://`. Browsers [restrict microphone access](https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getUserMedia) on ordinary HTTP pages. |
