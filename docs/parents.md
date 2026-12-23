# Ahoy for parents

**Your kid gets a phone. You stay captain.** It rings only for the people you have said yes to. You decide who can call, when,
and for how long, and you change your mind whenever you like. You set it up together, and both of you learn how a phone works.

![The hours of a kid, a question from them, and the first page of your controls](img/parents.png)

> [!WARNING]
> **Ahoy can't call 911 by itself.** It also needs power and internet. Keep a phone in the house that can call for help, and show
> your kid which one it is.

**Where things stand:** nobody has set up a box with real parts yet. We have walked every step below with a pretend home phone,
a pretend Tailscale and a real browser (Chrome's), and it works there. Until families have tried it at home, please don't count on it.

## Two ways to start

**Somebody you know has Ahoy already.** A friend's parents send you a link. You open it, say yes, and your kid can use an old
phone, a tablet or a laptop. There is nothing to buy or install. Your hours and rules are kept on that family's box, so choose
somebody you trust. You can stay there, or start your own later.

**Your family gets its own box.** That's the rest of this page. Your friends' families don't need one.

## What you need for your own box

| | |
|---|---|
| **The Ahoy box** | A small computer with our memory card in it, about the size of a deck of cards |
| **A phone adapter** | A white box that an ordinary home phone plugs into. Leave it out if you only want to use tablets and old cell phones |
| **A home phone** | Any ordinary one with push buttons: with a cord, or cordless with its base. Office phones don't work, and for a phone with a dial we can't promise it |
| **Internet at home** | A router with two free sockets |
| **A free account at Tailscale** | It gives your box an address, so that friends can reach it from their homes. You sign in with Google, Apple, Microsoft or GitHub |

The parts cost about $113 together, without the home phone, when we looked them up in December 2026. A new home phone is about $20.
After that there is nothing to pay each month: Ahoy is free, and so is this account for a family.

**One step still needs some computer skills:** putting Ahoy on the memory card. There is no finished card to buy or download yet.
[Here is how to make one](../deploy/card/README.md). If that page looks foreign, ask somebody who likes computers. It's one evening
for them, and you can do everything after it yourself.

## Set it up together

Each step says whose job it is.

**1. Plug it in** (together). The phone goes into the white adapter. The adapter and the box each get a network cable to your router,
and their power. Then wait a few minutes.

**2. Pick up the phone** (kid). It rings by itself. Pick it up and listen: it says that it works, and where to go on.

**3. Open `http://ahoy.local` on your cell phone** (parent). You have to be on your home Wi-Fi. This page belongs to the box and
leads you through the next two steps. If your phone can't find it, type the numbers that the voice in the home phone reads out.

**4. Get your address** (parent). Press **Get our address**, sign in at Tailscale, and say yes twice. After up to ten minutes
your box can be reached from everywhere. "What's going on here?" on that page explains why, and it's worth reading together.

**5. Become the captain** (parent). The page shows a link and a picture to scan. Open it on your own cell phone. From now on that
phone has your controls. We call them **the Helm**.

**6. Add your kid and talk about the hours** (together). When may friends call on a school day? What about weekends? You start with
sensible hours and change what doesn't fit. A rule that your kid helped to make is easier to keep.

**7. Say whose phone it is** (parent). The home phone is waiting in the Helm already. For a tablet or an old cell phone, press
**Set up a phone** and point its camera at the picture.

**8. Pick a flag** (kid). It's what friends see on their whole screen when your kid calls.

**9. Make the first call** (together). Call each other from two rooms.

**10. Invite the first friend** (parent). Press **Add somebody**, then **A friend**, and send the link to their parents. They say
yes for their family and set their own hours. In the end you compare four numbers with them, so you both know it's really you.

**11. Save a copy** (parent). In the Helm, open **Settings**, then **Save a copy**. If the box ever breaks, a new one can go on
where it stopped. Without a copy you'd start over.

## What you can do from the Helm

| You want to | Do this |
|---|---|
| Decide who can call | On your kid's page, **The crew** is the full list. Switch somebody off for a while, or take them out for good |
| Let Grandma call at any hour | Tap her name, then **Any time** |
| Set the hours | **Change hours**: open hours, school hours, quiet time and night. School days and other days each have their own |
| Limit the time with friends | **Time with friends**, on your kid's page. School days and other days can differ |
| Stop everything right now | **Hush**, for half an hour or until morning. Somebody who is on the phone gets two more minutes to say goodbye, if you like |
| Make an exception | **Open for now**, for 15, 30 or 60 minutes |
| Handle a holiday or a snow day | **Days off**. The hours of a weekend count |
| Know when somebody calls | **Ring my phone too**, on your kid's page |
| See who called, and when | **Calls**. You see names and times. Nobody can listen in or record |
| Share the job | **Settings**, then **Add a grown-up**. Each captain can do everything, and you both see who changed what |
| Keep curious fingers out | **Settings**, then **Set four digits** |

## What your kid can do

- Call the people in their crew during the hours you set, and leave them a message when nobody answers.
- Ask you for half an hour more, or for a new friend. The question comes to your phone, and you answer it there.
- Take a break from somebody, or ask for quiet, without telling you why.
- Press **Help**. It rings all grown-ups in your home at any hour. Phones where Ahoy is closed get a notification, and that can be
  missed, so it's not a replacement for 911.

Your kid sees the hours you set, and their phone tells them when you change something. Nothing about the rules is secret.

## On the home phone

Pick it up, and there is a dial tone. **1 to 9** call the crew, in the order you see in the Helm. **0** rings every grown-up in the
home at any hour. **★** plays the messages.

## On an old cell phone or tablet

Ahoy runs in the browser there. **Leave it plugged in, with Ahoy open.** Then it rings out loud. When Ahoy is closed, only a notification
comes, and some phones hold that back to save the battery. We've only tried Chrome's browser so far, not an iPhone or iPad.

## When something doesn't work

| | |
|---|---|
| **You want to know if the box is fine** | Open `http://ahoy.local` at home. It says what works, and what to do about the rest |
| **The internet is out** | Only home phones that are plugged into the box can still call each other. When it's back, everything goes on by itself |
| **The power is out** | Nothing works, the home phone neither. When it's back, give the box a few minutes |
| **The home phone is dead** | Unplug the white adapter for ten seconds, then plug it back in and give it two minutes |
| **You lost your phone** | On the box's page, press **I've lost all my phones** and sign in at Tailscale. If there's another captain, they can add your new phone in the Helm |
| **The box is broken** | Make a new one, open its page and choose **I have a copy from my old box** |
| **Tailscale wants you to sign in again** | That happens after half a year. The box's page reminds you before, and shows how to make the sign-in last |

## Straight answers

**Can somebody listen to the calls?** Not with Ahoy. It has no button for that, for you or for anybody else, and it never records a call.
The sound is locked on its way and opens at the other end. For a home phone that end is the box it's plugged into. Whoever runs a box
could change its software, though, so join only people you trust. Messages are different: they stay on the box until somebody deletes
them or their time is up.

**Who knows whom my kid calls?** You, and the box in your home. The people who make Ahoy don't, because nothing is sent to them.
Ahoy is a program, not a service. Tailscale sees that phones reach your box, but not who calls whom.

**What do friends' parents see?** Their own kid's calls and hours, and when your kid can be reached. Not your other kids, your rules or your
settings.

**Can my kid get around it?** The box decides about every call, so changing something on the phone doesn't help. It can't do anything
about other apps on a tablet, though. A home phone has none.

**Can strangers get in?** Only somebody with a link from you, and each link works once. A new friend can't call until you have confirmed
that it was really their family.

**Why is it free?** Because it's open source: everybody may use it, look inside, and make it better. That's a good evening for a curious
kid, too. Start with [how it works](how-it-works.md).
