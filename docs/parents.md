# Ahoy for parents

Give your kid a phone they can use without borrowing yours. A Raspberry Pi on the kitchen counter runs Ahoy
and makes the calls. You manage it from a web app on your own phone.

The people your kid can call are their **crew**. Your controls are the **Helm**.
A grown-up who can change those controls is a **captain**.

> [!WARNING]
> **Show your kid which phone to use in an emergency.** Ahoy needs power and a network.
> It can’t call 911 by itself. Help rings the captains in Ahoy, and a notification can be missed.

## Two ways to start

**You’re building the phone.** Follow the [build guide](build.md) together. You’ll need the Pi, a sound board,
a speaker or headphones, a memory card, and power. A USB number pad gives each of the first nine people a key.
You can try the button on the board first.

**Another family sent a link.** Open it and set your own rules. [Set up your kid’s phone](old-phones.md)
with a tablet, old cell phone, or laptop. The other family’s computer stores your settings, messages, and call history.
Pick a family you trust. You can skip the Pi setup.

Ahoy calls are free. You can add a [paid phone line](lines.md) later if you want to reach ordinary numbers.

## Set it up together

### 1. Listen to the Pi

After the first restart, the Pi rings. Press its button or any number key. Listen for the voice.
On your own phone, connect to your home WiFi and open [ahoy.local](http://ahoy.local).
Follow the sound check. If you hear nothing, [check the speaker](build.md#if-something-doesnt-work).

### 2. Get your address

Choose **Next: an address**, then **Get our address**. Sign in at Tailscale and return to the setup page.
Approve the second step to let phones reach Ahoy away from home. This can take a few minutes.

[Tailscale Funnel](https://tailscale.com/docs/features/tailscale-funnel) gives the app a public HTTPS address.
People can reach the sign-in page. They still need a link or your approval to join.
Keep setup and invitation links private.

### 3. Become the first captain

Choose **Open it on this phone**. Enter your first name and a name for your home.
Tap **Go to the Helm**, then **Switch on**. Allow the microphone.

Keep the secure address on this phone. Use it for calls and the Helm, even when you’re away.
Use **ahoy.local** at home to check the Pi or recover access.

### 4. Give your kid the phone

Tap **Add a kid**. Enter their first name and tap **Add to this home**.
Under **A new home phone is here**, tap **Choose whose phone it is** and choose your kid.

Pick a flag together. Tap the pencil beside your kid’s name to change it.
Open **Settings → Manage home phone** and check who’s on key **1**. Tap **Print a card** to put the flags beside the phone.

### 5. Call each other

Take your phone to another room. Leave Ahoy open. Have your kid press **1** on the keypad or press the board button once.
Answer and check that you each hear the other person. Hang up. Call your kid back and have them answer.

Now try it with the screen locked. Open **Settings → This phone** and turn on **Notifications**.
[An iPhone or iPad needs a Home Screen app](old-phones.md#2-connect-it) for this.
If you’d like the same key to try your cell number when you miss the app, [add a backup number](routing.md).

### 6. Save a copy

Open **Settings → Save a copy**. Choose a password you can find again.
Tap **Make the copy**, then **Save it on this phone**. Check your downloads for a file ending in `.ahoy`.
Keep it somewhere other than the Pi. Without the password, you can’t restore it.

Make a fresh copy after changing the crew or adding a phone line. [See how to move to a new Pi](install.md#backups).

## Make the keys easy to remember

| On the Pi | What happens |
|---|---|
| Press **1** through **9** | Call the person in that place in the crew. |
| Press the board button once, twice, or more, then pause | Call the first person, the second, and so on, up to nine. |
| Press the button or any number while it rings | Answer. |
| Press the button during a call, or press **−** on the keypad | Hang up. |
| Hold the button while the phone is ready, or press **✱** | Play messages. |
| Press **0** on the keypad | Ring the captains in Ahoy at any hour. Help never tries their backup numbers. |

Without a keypad, the board button can’t dial Help or an emergency number.
When you change the order of the crew, make a fresh card and check the keys together.

## Add a friend or a grown-up

On your kid’s page, choose **Add somebody**.

| Choose | What happens next |
|---|---|
| **A friend** | Send the link to their parent. Once they agree, compare the four digits by phone or in person. Tap **Yes, that’s them** only if they match. Each family sets its own hours. |
| **A grandparent or grown-up** | Send that person a link. They can call the kids you invite them for. They get no parent controls. |
| **A backup number** | Choose a grown-up already in the crew. [Give the same flag a second way to reach them](routing.md). |
| **A phone number** | Add someone who only uses an ordinary phone. The Pi uses your calling service for these calls. |

For a second parent who should have the same controls, choose **Settings → Add a grown-up**.

## Set the rules

Ask your kid when they’d like to call a friend on a school day. Open their page and set those hours together.
You can change them without touching the Pi.

![A child’s hours, a request to call, and a parent’s controls](img/parents.png)

| What you want | Where to tap |
|---|---|
| Set school nights and weekends | **Change hours**. Use **Days off** for holidays. |
| Limit how long friends can talk | **Time with friends** for the day, or a flag in **The crew** for **Longest call**. |
| Let Dad through at bedtime | Tap Dad in **The crew** and turn on **Any time**. |
| Allow calls in one direction | Tap a flag. You can change who calls and who answers separately. |
| Take a quiet half hour | **Hush**. Help and **Any time** contacts still get through. |
| Let a friend call now | **Open for now** for 15, 30, or 60 minutes. Their family’s rules still apply. |
| Answer a call for your kid | Turn on **Ring my phone too**. |
| See who called | Open **Calls**. Set how long to keep the list under **Settings**. |
| Protect the controls on your phone | **Settings → Set four digits**. Share the code only with other captains. |

In the web app, kids can ask to call someone, ask for more time, or take a break from someone.
On the Pi, talk through changes together. It has no screen to show them the new rules.

## When something doesn’t work

| What happened | What to do |
|---|---|
| The Helm offers a new version | [Save a copy first](build.md#when-theres-a-newer-ahoy). Tap **Update now**. All calls, including emergency calls, pause during the restart. |
| The Pi is quiet | Open [ahoy.local](http://ahoy.local) on your home WiFi. Check the sound board and keypad. [Try the sound check](build.md#if-something-doesnt-work). |
| Dad’s app works but his cell number doesn’t ring | [Check the line, the number, and the crew](routing.md#if-the-number-stays-quiet). |
| You changed routers | Connect the Pi to your router with an Ethernet cable. You can leave it connected. |
| The power or internet went out | Use another phone. When service returns, give the Pi a few minutes and check it at **ahoy.local**. |
| Tailscale needs you to sign in again | Follow the notice on **ahoy.local**. Check that the request came from your Pi. |
| You lost a phone | Use another paired captain’s phone to add a replacement if permitted. Remove the lost phone from its owner’s page. |
| You lost every captain’s phone or forgot the four digits | At home, choose **I’ve lost all my phones** on **ahoy.local**. Follow the Tailscale check. Remove any lost phones after you get back in. |
| Someone started recovery without you | Don’t approve a Tailscale sign-in. Tell the other captains. Wait at least 15 minutes for the request to expire. |
| The Pi or card broke | Keep the old Pi off. Prepare a spare card. Choose **I have a copy from my old box** before setting up a new family. |

## Who can see or hear what?

Ahoy keeps call history and voice messages on the computer that hosts your home. The Helm has no button to listen to a
live call. A captain can play a kid’s saved messages if the settings allow it. Your kid can see when you listen.

Friends’ parents can see calls involving their own kids. The person who runs the server can access its files.
Phone companies handle calls to regular numbers, and [caller ID can be faked](https://consumer.ftc.gov/consumer-alerts/2016/05/scammers-can-fake-caller-id-info).
If somebody made their own phone, the computer that runs Ahoy opens its sound and locks it again.
[See who can hear a call like that](make-a-phone.md#who-can-hear-a-call).

Read [how calls work](how-it-works.md), [what a phone line changes](lines.md), and [what has been tested](../README.md#what-has-been-tested).
