Ahoy is a private phone system for your family: kids call the people you've said yes to, on a phone you build or one you have.

**New in this version**

- **Your phone gets the next version from the Helm.** The Helm tells you when there's a newer Ahoy. Press **Update now**. If something doesn't work, the one from before comes back by itself.
- A click in the Helm no longer gets lost when something changes on the page while you press the button.

**Do you have 0.1.0?** It doesn't have that button yet, so you update by hand this one time, and nothing your family has set up is lost. The [build guide](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/build.md#when-theres-a-newer-ahoy) has the steps for the phone from the kit. If you installed the package, [install the newer one the same way](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/install.md#4-keep-it-running).

| You want | Take |
|---|---|
| To build the phone from a Raspberry Pi, a sound board, and a keypad | **ahoy-hat-card.zip**, and the [build guide](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/build.md) |
| To make a phone or a server from any computer with Debian, Ubuntu, or Raspberry Pi OS | The commands in [Make a phone from any Linux computer](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/any-computer.md), or in [Install Ahoy](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/install.md). They get the right **ahoyphone** package for you |
| To run it on a Mac or a Windows PC | **ahoy_macos_arm64.tar.gz** for a Mac with an Apple chip, **ahoy_macos_amd64.tar.gz** for an older one, or **ahoy_windows_amd64.zip** |

New here? Start with [Ahoy for parents](https://github.com/Fox-Hill-AI/ahoy/blob/main/docs/parents.md).

> [!WARNING]
> **Ahoy can't call 911 by itself.** Keep a phone in the house that can, and show your kids which one it is.

This is an early version, and no family uses it every day yet. [What has been tested](https://github.com/Fox-Hill-AI/ahoy#what-has-been-tested) says what we've tried and what we haven't. If you try something new, please [tell us how it went](https://github.com/Fox-Hill-AI/ahoy/blob/main/CONTRIBUTING.md).

**SHA256SUMS** has the checksums of all files. **update.json** and **update.json.sig** are for the box: that's how it finds a new version by itself.
