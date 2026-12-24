# Ahoy for parents

**An ordinary home phone, with controls for you.**

Ahoy is an alternative to handing your kid a smartphone with a screen. They pick up, press a key, and call their friends and the
people you trust. You decide who, when and for how long, and you can change your mind whenever you like. You and your kid set it up
together, and you both find out how a phone works.

![The hours of a kid, a question from them, and the first page of your controls](img/parents.png)

> [!WARNING]
> **Ahoy can't call 911 by itself.** It also needs power and internet. Keep a phone in the house that can call for help, and show
> your kid which one it is.

## Two ways to start

**A family you know already has Ahoy.** They send you a link. You open it and say yes, and your kid can call from an old cell phone,
a tablet or a laptop. There is nothing to buy or install. Your rules are kept on that family's box, so pick somebody you trust. You
can get your own box later, but you'd set it up from the beginning.

**You want your own box.** That's the rest of this page. Your kids' friends don't need one. They join yours.

## What you need

| | |
|---|---|
| **A home phone** | Any ordinary one with push buttons, corded or cordless |
| **A phone adapter** | A small box that the phone plugs into |
| **A Raspberry Pi with Wi-Fi** | A computer about the size of a deck of cards. It runs Ahoy from a memory card |
| **A free Tailscale account** | It gives your box an address, so friends can reach it from their homes. You sign in with Google, Apple, Microsoft or GitHub |

The parts were about $110 in December 2026, and a new home phone is about $20. Ahoy is free. There is no monthly bill, unless you want
a real phone number.

The [build guide](build.md) lists the parts and shows how to put Ahoy on the memory card.

## Set it up together

The build guide has the first three steps, too, in smaller pieces. If you come from there, go on with step 4.

**1. Plug it in** (together). Phone into the adapter. Adapter into the Raspberry Pi. Then plug in the power. After a few minutes the
phone rings, and a voice says what to do next.

**2. Put it on your Wi-Fi** (parent). On your cell phone, join the Wi-Fi called **Ahoy**. A page opens. If it doesn't, tap **Ahoy** once
more. Pick your home Wi-Fi, type its password, and press **Connect**.

**3. Answer the phone** (kid). It rings again after about a minute. Pick it up, and the voice says whether it worked. If it did, your
cell phone goes back on your home Wi-Fi, too.

**4. Get your address** (parent). Open `http://ahoy.local` on your cell phone and press **Get our address**. Sign in at Tailscale and
say yes twice. It can take ten minutes. "What's going on here?" on that page is worth reading together while you wait.

**5. Become the captain** (parent). Open the link on the page, or scan the picture. Type your name, name your home, and press
**Go to the Helm**. The Helm is what we call your controls. Press **Switch on** and allow the microphone. Then open **Settings**,
**This phone**, and turn on notifications, so that your kid's questions reach you when Ahoy is closed.

**6. Add your kid and agree on the hours** (together). When can friends call on a school day? What about weekends? A rule that your
kid helped to make is easier to keep.

**7. Say whose phone it is** (parent). The home phone is already waiting in the Helm. For a tablet or an old cell phone, open your
kid's page, press **Set up a phone** and point its camera at the picture.

**8. Pick a flag** (kid). Friends see it on their whole screen when your kid calls. With only a home phone, pick it together in the
Helm: press the pencil on your kid's page.

**9. Make the first call** (together). Leave Ahoy open on your phone, go to another room, and call each other.

**10. Invite the first friend** (parent). On your kid's page, press **Add somebody**, then **A friend**, and send the link to their
parents. They say yes and set their own hours. Then you each see four numbers. Ask the parents for theirs. If they match,
press **Yes, that's them**, and the kids can call each other.

**11. Save a copy** (parent). In the Helm, open **Settings**, then **Save a copy**. Choose a password and write it down, because
nobody can look it up for you. If the box ever breaks, a new one goes on from the day of your last copy.

## What you can do from the Helm

| You want to | Do this |
|---|---|
| Decide who can call | On your kid's page, **The crew** is the full list. Switch somebody off for a while, or take them out for good |
| Let Grandma call at any hour | Tap her name, then **Any time** |
| Let Grandma call from any phone | **Settings**, then **Get a phone number**. You bring the calling service you like, and the Helm walks you through it |
| Set the hours | **Change hours**. School days and other days each have their own |
| Limit the time with friends | **Time with friends**, on your kid's page |
| Stop everything right now | **Hush**, for half an hour, an hour, three hours, or until 7 am. **Any time** people and Help still get through |
| Make an exception | **Open for now**, for 15, 30 or 60 minutes |
| Handle a holiday or a snow day | **Days off**. The hours of a weekend count |
| Know when somebody calls | **Ring my phone too**, on your kid's page |
| See who called, and when | **Calls**. You see names and times. Nobody can listen in or record |
| Share the job | **Settings**, then **Add a grown-up**. You both see who changed what |
| Keep curious fingers out | **Settings**, then **Set four digits** |

Nothing about the rules is secret. Your kid sees the hours you set, and their phone tells them when you change something.

## What your kid can do

- Call the people in their crew during the hours you set, and leave them a message when nobody answers.
- Ask you for half an hour more, or for a new friend. The question comes to your phone, and you answer it there.
- Take a break from somebody, or ask for quiet, without telling you why.
- Press **Help**. It rings all grown-ups in your home at any hour. A phone where Ahoy is closed only gets a notification, and that can be
  missed. So it's not a replacement for 911.

**On the home phone,** keys **1 to 9** call the crew, in the order you see in the Helm. **0** rings every grown-up in the home at any
hour. **★** plays the messages. For more time or a new friend, your kid asks you in person.

**On an old cell phone or tablet,** Ahoy runs in the browser. Leave it plugged in with Ahoy open, and it rings out loud. When Ahoy is
closed, a notification comes instead.

## When something doesn't work

| | |
|---|---|
| **You want to know if the box is fine** | Open `http://ahoy.local` at home. It says what works, and what to do about the rest |
| **The internet is out** | Only home phones on the same box can still call each other. When it's back, everything goes on by itself |
| **The power is out** | Nothing works, the home phone neither. When it's back, give the box a few minutes |
| **You have a new router or a new Wi-Fi password** | Pick up the home phone. When the voice says that it can't reach your Wi-Fi, press **#**. Now you have 15 minutes to do step 2 again |
| **The home phone is dead** | Unplug the adapter for ten seconds, plug it back in, and give it two minutes |
| **You lost your phone** | Another captain can add your new phone in the Helm, and remove the lost one. Are you the only captain? Press **I've lost all my phones** on the box's page and sign in at Tailscale |
| **You forgot the four digits** | Press **I've lost all my phones** too. The digits are gone after that, and the Helm opens again |
| **Your phone says that somebody lost all their phones, and it wasn't you** | Don't sign in at Tailscale for the next fifteen minutes, whoever asks you to. Whoever pressed that button wants to become a captain |
| **The box is broken** | Unplug it and make a new one. Open its page, and before anything else choose **I have a copy from my old box**. Then unplug the adapter for ten seconds |
| **Tailscale wants you to sign in again** | That happens after half a year. The box's page reminds you before, and shows how to make the sign-in last |

## Straight answers

**Can somebody listen to the calls?** Ahoy has no button for that, for you or for anybody else, and it never records a call. The sound is
locked on its way and opens at the other end. For a home phone, that end is the box it's plugged into. Whoever runs a box could change
its software, though, so join only people you trust. Messages stay on the box until somebody deletes them or their time is up.

**Who knows whom my kid calls?** You, and the box in your home. The people who make Ahoy don't, because nothing is sent to them.
Tailscale sees that phones reach your box, but not who calls whom.

**What do friends' parents see?** Their own kid's calls, so also those with your kid, and whether your kid can be reached right now. Not
your rules, your settings or your other kids. The sound goes straight from home to home, so somebody who knows how can find out your
internet address during a call, as with many other call apps. It tells about where you live, but not the street.

**Can my kid get around it?** The box decides about every call, so changing something on the phone doesn't help. It can't do anything
about other apps on a tablet. A home phone has none.

**Can strangers get in?** Only somebody with a link from you, and each link works once. A new friend can't call until you have checked
the four numbers with their parents. Families who have joined your box can invite friends of their own to it. You hear about each new
family, and can remove it in **Settings**. None of them can call your kid without your yes.

**Why is it free?** It's open source. Everybody may use it, look inside, and make it better. If your kid is curious, start with
[how it works](how-it-works.md).

---

This guide describes the finished Ahoy. What has been tested so far is on the [front page](../README.md#what-has-been-tested).
