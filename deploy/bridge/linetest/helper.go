package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/Fox-Hill-AI/ahoy/internal/ata"
)

// helper looks for the adapter and helps with the one thing a person may have to type: the password on its label.
type helper struct {
	find    func(context.Context) ([]ata.Found, error)
	install func(context.Context, ata.Found, string) error
	out     io.Writer
	ready   <-chan struct{} // closed when the phone is there
	every   time.Duration
	// patience is how long an adapter may take from the moment it was found, or was set up.
	patience time.Duration
	file     string // where the adapter's new password is
}

const (
	again = "Look at the label again: big and small letters matter."
	reset = "Was this adapter set up before, by another computer or by an Ahoy box? Then the label doesn't count any more. " +
		"Pull its network cable out, but leave its power on. Press a paper clip into its tiny reset hole for seven seconds. Plug the cable back in, wait three minutes, and type the password from the label."
	blocked = "The adapter is on your network, but it hasn't reached this window. Most often Windows is in the way. Open Windows Security, " +
		"then Firewall & network protection, then \"Allow an app through firewall\", and tick Private for ahoy-phone-check. " +
		"Then unplug the adapter's power, plug it back in and wait three minutes."
)

func (h helper) run(ctx context.Context, typed <-chan string) {
	say := func(s string, a ...any) { fmt.Fprintf(h.out, "\n"+s+"\n", a...) }
	var known []ata.Found
	looks := 0
	var waiting time.Time // since when it should be here any minute
	look := time.NewTimer(0)
	defer look.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.ready:
			say("The phone is there. Lift the handset: you should hear a dial tone. Press some keys and watch this window.\nPress 1 and hang up: the phone rings. Press 0: you hear yourself.\n")
			return
		case <-look.C:
			look.Reset(h.every)
			if !waiting.IsZero() && time.Since(waiting) > h.patience {
				waiting = time.Time{}
				say(blocked)
			}
			fs, err := h.find(ctx)
			if err != nil {
				if looks == 0 && ctx.Err() == nil {
					say("We can't look for the adapter (%v). It may still come by itself.", err)
				}
				looks++
				continue
			}
			if looks++; len(fs) == 0 && looks%12 == 0 {
				say("No adapter yet. Is its cable in the router, and does its power light glow? The computer has to be on the same router.")
			}
			isNew := false // everyone keeps the number that a person has seen
			for _, f := range fs {
				if i := slices.IndexFunc(known, func(k ata.Found) bool { return k.MAC == f.MAC }); i >= 0 {
					known[i].Addr = f.Addr
				} else {
					known, isNew = append(known, f), true
				}
			}
			if isNew {
				if waiting.IsZero() {
					waiting = time.Now()
				}
				say("We found this on your network:")
				for i, f := range known {
					fmt.Fprintf(h.out, " %d  %s  at %s\n", i+1, pretty(f.MAC), f.Addr)
				}
				fmt.Fprintln(h.out, "That number is on the adapter's label too, as MAC. It may set itself up within three minutes.\nIf it doesn't, or if you don't want to wait: type the password from its label, and press Enter.")
			}
		case label, ok := <-typed:
			if !ok {
				typed = nil
				continue
			}
			if label == "" {
				continue
			}
			f, password, err := pick(known, label)
			if err != nil {
				say("%v", err)
				continue
			}
			say("Setting up the adapter. This takes up to two minutes.")
			var wrong ata.WrongPassword
			switch err := h.install(ctx, f, password); {
			case err == nil:
				waiting = time.Now()
				say("Done. The adapter restarts now, and the phone should be there in two minutes.\nThe adapter has a new password, and the one on its label doesn't count any more. The new one is in this file:\n%s", h.file)
			case errors.As(err, &wrong) && wrong.Left > 0:
				say("The adapter says that this isn't its password. %s It takes %d more tries.\n%s", again, wrong.Left, reset)
			case errors.As(err, &wrong):
				say("The adapter says that this isn't its password. %s\n%s", again, reset)
			case errors.Is(err, ata.ErrLocked):
				say("The adapter has heard too many wrong passwords and takes none right now. Wait five minutes, then try once more.")
			case errors.Is(err, ata.ErrSilent):
				say("The adapter doesn't answer yet. A new one is busy for a few minutes. Wait a little, then type the password again.")
			default:
				say("That didn't work: %v\nUnplug the adapter, plug it in again, wait three minutes and type the password again.", err)
			}
		}
	}
}

// pick finds out which adapter the password is for. With more than one, its number comes first: "2 abcDEF12".
func pick(known []ata.Found, typed string) (ata.Found, string, error) {
	switch len(known) {
	case 0:
		return ata.Found{}, "", errors.New("We haven't found an adapter yet. Please wait.")
	case 1:
		return known[0], typed, nil
	}
	for i, f := range known {
		if p, ok := strings.CutPrefix(typed, fmt.Sprintf("%d ", i+1)); ok {
			return f, strings.TrimSpace(p), nil
		}
	}
	return ata.Found{}, "", errors.New("There is more than one. Type the number in front of yours, a space, and the password. For example: 1 abcDEF12")
}

func pretty(mac string) string {
	var p []string
	for i := 0; i+1 < len(mac); i += 2 {
		p = append(p, strings.ToUpper(mac[i:i+2]))
	}
	return strings.Join(p, ":")
}
