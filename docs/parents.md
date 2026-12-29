# Ahoy for parents

**A home phone you build, with controls for you.**

Ahoy is an alternative to handing your kid a smartphone with a screen. They call their friends and the people you trust. You decide who,
when, and for how long, and you can change your mind whenever you like. You and your kid build the phone together, and you both find out
how a phone works.

![The hours of a kid, a question from them, and the first page of your controls](img/parents.png)

> [!WARNING]
> **Ahoy can't call 911 by itself.** It also needs power and internet. Keep a phone in the house that can call for help, and show
> your kid which one it is.

## Two ways to start

**A family you know already has Ahoy.** They send you a link. You open it and say yes, and your kid can call from an old cell phone,
a tablet, or a laptop. There's nothing to buy or build. Your rules are kept on that family's Raspberry Pi, so pick somebody you trust.
You can build your own phone later, but you'd set it up from the beginning.

**You want to build your own.** That's the rest of this page. Your kids' friends don't need one. They join yours.

## What you need

| | |
|---|---|
| **A Raspberry Pi with Wi-Fi** | A computer about the size of a deck of cards. It runs Ahoy from a memory card |
| **A sound board** | It goes on top of the Raspberry Pi and brings sound in and out of it |
| **A keypad** | The keys your kid presses to call people. It plugs into the Raspberry Pi |
| **A small speaker or headphones** | They plug into the sound board, which has microphones but no speaker |
| **A free Tailscale account** | It gives your Ahoy an address, so friends can reach it from their homes. You sign in with Google, Apple, Microsoft, or GitHub |

You buy the parts once. Ahoy is free. There's no monthly bill, unless you want a real phone number.

The [build guide](build.md) lists the parts and shows how to put Ahoy on the memory card. You don't have to solder anything or write any
code.

These aren't the only parts that work. An old laptop with a headset can be the phone, and so can a tablet. [Choose your
hardware](hardware.md) compares them.

## Set it up together

The build guide has the first four steps in smaller pieces. If you come from there, go on with step 5.

**1. Get the memory card ready** (parent). On your computer, put Ahoy on the card, and give it the name and the password of your home
Wi-Fi.

**2. Put the sound board on the Raspberry Pi** (kid). Do this before anything is plugged in. Slide the memory card in first. Then press the
board down all the way.

**3. Connect the keypad and the speaker** (kid). The keypad goes into the Raspberry Pi, and the speaker goes into the sound board.

**4. Turn it on** (together). Plug in the power. After a few minutes it rings. Press any number key, and a voice says what to do next.

**5. Get your address** (parent). Open `http://ahoy.local` on your cell phone. The page helps you try the sound first. Then press **Get
our address**, sign in at Tailscale, and say yes twice. It can take ten minutes. "What's going on here?" on that page is worth reading
together while you wait. When the page says "the box," it means the Raspberry Pi.

**6. Become the captain** (parent). Open the link on the page, or scan the picture. Type your name, name your home, and press
**Go to the Helm**. The Helm is what we call your controls. Press **Switch on** and allow the microphone. Then open **Settings**,
**This phone**, and turn on notifications, so that your kid's questions reach you when Ahoy is closed.

**7. Add your kid and agree on the hours** (together). When can friends call on a school day? What about weekends? A rule that your
kid helped to make is easier to keep.

**8. Say whose phone it is** (parent). The phone you built is already waiting in the Helm. For a tablet or an old cell phone, open your
kid's page, press **Set up a phone**, and point its camera at the picture.

**9. Pick a flag** (kid). Friends see it on their whole screen when your kid calls. The phone you built has no screen, so pick the flag
together in the Helm. Press the pencil on your kid's page.

**10. Make the first call** (together). Leave Ahoy open on your phone, go to another room, and call each other.

**11. Invite the first friend** (parent). On your kid's page, press **Add somebody**, then **A friend**, and send the link to their
parents. They say yes and set their own hours. Then you each see four numbers. Ask the parents for theirs. If they match,
press **Yes, that's them**, and the kids can call each other.

**12. Save a copy** (parent). In the Helm, open **Settings**, then **Save a copy**. Choose a password and write it down, because
nobody can look it up for you. If the Raspberry Pi or its memory card ever breaks, a new one goes on from the day of your last copy.

## What you can do from the Helm

| You want to | Do this |
|---|---|
| Decide who can call | On your kid's page, **The crew** is the full list. Switch somebody off for a while, or take them out for good |
| Let Grandma call at any hour | Tap her name, then **Any time** |
| Let Grandma call from any phone | **Settings**, then **Get a phone number**. You bring the calling service you like, and the Helm walks you through it |
| Set the hours | **Change hours**. School days and other days each have their own |
| Limit the time with friends | **Time with friends**, on your kid's page |
| Stop everything right now | **Hush**, for half an hour, an hour, three hours, or until 7 am. **Any time** people and Help still get through |
| Make an exception | **Open for now**, for 15, 30, or 60 minutes |
| Handle a holiday or a snow day | **Days off**. The hours of a weekend count |
| Know when somebody calls | **Ring my phone too**, on your kid's page |
| See who called, and when | **Calls**. You see names and times. Ahoy has no button to listen in, and it doesn't record calls |
| Share the job | **Settings**, then **Add a grown-up**. You both see who changed what |
| Keep curious fingers out | **Settings**, then **Set four digits** |
| Get the newest Ahoy | The Helm tells you when there's one. Press **Update now**. For about a minute no calls get through, not even to 911 |

Nothing about the rules is secret. The app shows your kid the hours you set, and tells them when you change something. The phone you
built has no screen, so tell them yourself.

## What your kid can do

**On the phone you built:**

- Keys **1 to 9** call the crew during the hours you set. The Helm shows who is on which key. When it rings, any number key answers.
  The **minus** key hangs up.
- **0** is Help. It rings every grown-up in your home at any hour. A phone where Ahoy is closed only gets a notification, and that can be
  missed. So it's not a replacement for 911.
- The **star** key plays the messages people left.

For more time or a new friend, your kid asks you in person.

**In the app,** on an old cell phone, a tablet, or a laptop, they can do all that, and also:

- Leave a message when nobody answers.
- Ask you for half an hour more, or for a new friend. The question comes to your phone, and you answer it there.
- Take a break from somebody, or ask for quiet, without telling you why.

The app runs in the browser. Leave the tablet plugged in with Ahoy open, and it rings out loud. When Ahoy is closed, a notification comes
instead.

## When something doesn't work

| | |
|---|---|
| **You want to know if everything is fine** | Open `http://ahoy.local` at home. It says what works, and what to do about the rest |
| **The internet is out** | The phone can't call anybody. When the internet is back, everything goes on by itself |
| **The power is out** | Nothing works. When it's back, give the phone a few minutes |
| **You have a new router or a new Wi-Fi password** | Connect the Raspberry Pi to your router with a network cable. It works right away, and the cable can stay there |
| **You can't hear anything** | Is the speaker switched on, and is it plugged into the sound board? The build guide has [more to try](build.md#if-something-doesnt-work) |
| **You lost your phone** | Another captain can add your new phone in the Helm, and remove the lost one. Are you the only captain? Open `http://ahoy.local`, press **I've lost all my phones**, and sign in at Tailscale |
| **You forgot the four digits** | Press **I've lost all my phones** too. The digits are gone after that, and the Helm opens again |
| **Your phone says that somebody lost all their phones, and it wasn't you** | Don't sign in at Tailscale for the next 15 minutes, whoever asks you to. Whoever pressed that button wants to become a captain |
| **The Raspberry Pi or the card is broken** | Unplug it, and get a new one ready with the build guide. Open `http://ahoy.local` and choose **I have a copy from my old box** before you do anything else |
| **Tailscale wants you to sign in again** | That happens after half a year. The page at `http://ahoy.local` reminds you before, and shows how to make the sign-in last |

## Straight answers

**Can somebody listen to the calls?** Ahoy has no button for that, for you or for anybody else, and it never records a call. The sound is
locked on its way and opens at the other end. Whoever runs an Ahoy could change its software, though, so join only people you trust.
Messages stay on your Raspberry Pi until somebody deletes them or their time is up.

**Does the phone we built listen all the time?** No. Its microphones are on while it rings, while somebody uses it, and when you test the
sound. When all three lights on the sound board stay green, the other side can hear you.

**Who knows whom my kid calls?** You, and the Raspberry Pi in your home. The people who make Ahoy don't, because nothing is sent to them.
Tailscale sees that phones reach your Ahoy, but not who calls whom.

**What do friends' parents see?** Their own kid's calls, so also those with your kid, and whether your kid can be reached right now. Not
your rules, your settings, or your other kids. The sound goes straight from home to home, so somebody who knows how can find out your
internet address during a call, as with many other call apps. It tells about where you live, but not the street.

**Can my kid get around it?** The Raspberry Pi decides about every call, so changing something on a tablet doesn't help. It can't do
anything about other apps on a tablet. The phone you built has none.

**Can strangers get in?** Only somebody with a link from you, and each link works once. A new friend can't call until you have checked
the four numbers with their parents. Families who have joined your Ahoy can invite friends of their own to it. You hear about each new
family, and can remove it in **Settings**. None of them can call your kid without your yes.

**Why is it free?** It's open source. Everybody may use it, look inside, and make it better. If your kid is curious, start with
[how it works](how-it-works.md).

---

This guide describes the finished Ahoy. What has been tested so far is on the [front page](../README.md#what-has-been-tested).
