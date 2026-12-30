# One key for Dad

Your kid wants to call Dad. They shouldn’t have to know whether he has the app open.

Keep Dad’s flag in the crew and put his cell number behind it. Your kid presses the same key at breakfast,
on the way out the door, or when Dad’s away. The Pi decides which phone to ring.

<p>
  <img src="img/home.png" alt="Home phone shows Dad on key 1" width="220">
  <img src="img/route.png" alt="How to reach Dad shows the app first and the backup number second" width="220">
  <img src="img/card.png" alt="A printable card with the names and flags for each key" width="220">
</p>

## Before you start

- Make an [Ahoy call](parents.md#set-it-up-together) between the Pi and Dad’s web app. Leave the app open for this first call.
- Connect [a phone line](lines.md) in **Settings**. You need a calling service that can dial Dad’s cell.
  Check the rates. The service can charge for a call that goes to voicemail.
- Use a captain’s phone in the family that runs the Pi. Use Ahoy v0.4.0 or later.
  [Check your build](build.md#when-theres-a-newer-ahoy) if the controls are missing.

## Set it up

1. Open the Helm and tap **Settings → Manage home phone**. On your kid’s phone card, tap Dad’s flag.
   You can also open your kid’s page and tap Dad under **The crew**.
2. Check that your kid can call Dad. Tap **Add a backup number**.
3. Enter Dad’s full cell number, including the country code. Choose the line that should pay for the call if you have more than one.
4. Leave **Allow calls from this number** off for now. Tap **Save backup number**.
5. Look for **Ahoy, then phone** under Dad’s name. Use **Change the order** to put him on key **1**.
   Choose **Print a card** to put the names and flags beside the keypad.

For a keypad with removable labels, turn on **Include key labels** before printing.
Print at 100% and measure the 50 mm line. Try one 10 mm square before cutting the rest.
The squares show a digit and a flag. Empty and paused keys get a digit alone.

The number belongs to Dad’s entry in this kid’s crew. Repeat for another kid if you want the same rule there.
The kid’s app shows Dad’s name and flag. The backup number stays in the Helm.

**Dad doesn’t have a flag yet?** If he already belongs to this home, pick his name under **Add somebody**.
Otherwise, use **A grandparent or grown-up** to invite him. Choose **Settings → Add a grown-up** only if he should
also manage the kids’ phones. You can add a backup number to a grown-up in your own home.

**Dad appears twice?** Open the entry for Dad’s app. Tap **Add a backup number → Use a number in this crew**.
Choose Dad cell, check the number, and tap **Save backup number**. Read the changes before you tap **Combine entries**.

Dad keeps his app flag, hours, and permissions. He takes the earlier spot. If his cell was on key **9** and his app
was eleventh, **9** now rings his app first. People after the later entry move up one place.
Check the order and print a new card. Calls from the number need fresh permission. The list shows grown-up numbers
your kid can call through a saved line.

## What happens when your kid calls

| What the Pi sees | What it does |
|---|---|
| Dad has Ahoy open, or Ahoy can send his device a notification | Give the app up to 15 seconds. Dad can answer from any of his paired devices. |
| No device can ring or get a notification | Try the backup number right away if the line is ready. |
| Nobody answers in Ahoy | Stop ringing the app. Check the rules and line again. Try the number once. |
| Dad answers, taps **Not now**, or is already on an Ahoy call | Leave the number alone. |
| Your kid hangs up or the Pi loses the caller | Cancel the attempt. |
| The phone line is down | Keep the app available. The Pi won’t pick a different line. |
| The rules block the call | Neither route gets around them. |

The 15 seconds count toward the 45 seconds Ahoy gives the whole call. In v0.4.1 and later, two short tones
on the Pi mean it’s trying the phone number. They repeat while it waits. The usual ring comes back
if the service reports ringing. On the screen, **Trying the phone number** changes to **Ringing by phone**.
Dad’s carrier can send the call straight to voicemail. That counts as an answer.

Ahoy checks the app connection and whether it has somewhere to send a notification. WiFi and mobile data can both work.
The Pi can’t tell whether Dad heard his phone. A closed web app may get a notification instead of a ringtone.

On Dad’s phone, open **Settings → This phone** and turn on **Notifications**.
If Ahoy can’t check them, keep the app open for calls. Tap **Check notifications again** when you’re back online.
The check won’t turn them on.
On an iPhone or iPad, [add Ahoy to the Home Screen first](https://webkit.org/blog/13878/web-push-for-web-apps-on-ios-and-ipados/).
Open it from that icon and check that it shows Dad’s name. If it asks to pair, [add another phone](old-phones.md).
Check Focus settings if the notification stays quiet.

## Try it while you’re together

Use your own number or ask the person who will answer. Try these calls in separate rooms.

1. Leave Dad’s app open. Press Dad’s key once. If he’s on **9**, give the keypad 3 seconds to finish dialing.
   Answer in Ahoy and check that you both hear each other.
2. Call again. Tap **Not now**. Dad’s cell number should stay quiet.
3. Call once more. Leave the app alone and keep the call open for up to 45 seconds.
   Answer on Dad’s regular phone when it rings. Check the sound both ways.
4. Repeat with the screen locked. Try again away from home WiFi. Check how long the notification takes on the phone Dad carries.

To stop trying the number, tap Dad’s flag, then **Ahoy, then phone → Remove backup number**.
Dad stays in the crew. To change a number or a line, open the same screen and save the new details.

## If Dad calls back

A backup number starts out for outgoing calls only. Dad can still call from Ahoy if your rules allow it.
To take calls from his regular number too, turn on **Allow calls from this number**. Check that Dad can call your kid
in the crew and that the same line rings your kid. Recheck this permission when you change the number or line.

To let Dad reach the kids at bedtime too, turn on **Any time** on his flag in the crew.
It applies to his app and to calls you’ve allowed from his number, even during quiet time.

The phone company supplies the caller ID. [Someone can fake it](https://consumer.ftc.gov/consumer-alerts/2016/05/scammers-can-fake-caller-id-info).
The app labels these calls **by phone**. Leave callbacks off if you only need your kid to reach Dad.

> [!WARNING]
> **Help** on key **0** rings the captains in Ahoy. It never tries their backup numbers.
> Ahoy can’t call 911 by itself. Keep a phone your kid can use in an emergency.
> After an emergency call through a configured line, Ahoy can let unknown callers through on that line for two hours
> so a dispatcher can call back. [Read about emergency calls](lines.md).

## If the number stays quiet

Open **Calls** in the Helm and find the call by time. **By phone** means Ahoy tried the line.
Only Dad can tell you whether he heard the phone ring. If you keep call history, calls made on v0.4.1
or later show what the service reported. Older calls keep their original details.

| What you see | What to try |
|---|---|
| **Not now** in the app | Leave the app ringing on the next call. Declining stops both attempts. |
| **Hung up before the answer** | Check how long the call stayed on the line. Give the next call the full 45 seconds. |
| **Phone call failed** | Read the line below it. If several numbers fail, [check the calling service](lines.md#good-to-know) before editing Dad’s entry. |
| **The service reported ringing** | Check Dad’s missed calls, voicemail, and settings for silencing callers. |

If Ahoy skipped the number, check Dad’s flag. **Paused**, **On a break**, or a rule about hours can stop the call.
**Check backup number** means the Pi can’t use that number right now. Open it and check the line and the full number.
After removing a line, choose a new one explicitly. A working app call alone doesn’t tell you whether your provider can reach a cell.

If the Pi itself is quiet, open [ahoy.local](http://ahoy.local) from the home network.
[Check the speaker and keypad](build.md#if-something-doesnt-work) before changing the number.
