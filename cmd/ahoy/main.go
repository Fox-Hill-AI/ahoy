// Command ahoy is a phone system for one family and the people they trust: one
// program with the server, the phone app and the parent controls in it.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	_ "time/tzdata" // small systems come without the list of time zones

	"github.com/Fox-Hill-AI/ahoy/internal/server"
	"github.com/Fox-Hill-AI/ahoy/internal/store"
)

// version is set when a release is built.
var version = "dev"

const usage = `Ahoy: a private phone system for your family.

  ahoy box       all of it in one small computer at home, set up from a cell phone
  ahoy serve     run the server, with the phone app and the Helm in it
  ahoy bridge    make this computer an Ahoy phone, or an old telephone
  ahoy sound     try the speaker, the microphone and the keypad of a phone you build
  ahoy link      sign a captain in again who lost every phone
  ahoy backup    save a copy of everything while the server runs
  ahoy version   say which version this is

Add -h to a command to see its settings. Every setting can also come from the
environment: --data is AHOY_DATA, --behind-proxy is AHOY_BEHIND_PROXY.

By itself Ahoy can't call 911. Keep a phone in the house that can.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "ahoy:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	name := ""
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	switch name {
	case "serve":
		return serve(ctx, args)
	case "box":
		return runBox(ctx, args)
	case "bridge":
		return runBridge(ctx, args)
	case "sound":
		return sound(ctx, args)
	case "link":
		return link(args)
	case "backup":
		return backup(ctx, args)
	case "keep":
		return keep(ctx, args)
	case "version", "--version", "-v":
		fmt.Println("ahoy", version, revision())
		if at, err := filepath.EvalSymlinks(chosen); err == nil && strings.HasPrefix(at, keeperDir) {
			fmt.Println("The box runs a newer one:", filepath.Base(at))
		}
		return nil
	case "", "help", "--help", "-h":
		fmt.Print(usage)
		return nil
	}
	return fmt.Errorf("there is no command %q. Try: ahoy help", name)
}

func revision() string {
	info, _ := debug.ReadBuildInfo()
	if info == nil {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == "vcs.revision" && len(s.Value) >= 12 {
			return "(" + s.Value[:12] + ")"
		}
	}
	return ""
}

// flags is a flag set whose defaults can come from the environment.
type flags struct{ *flag.FlagSet }

func newFlags(name, about string) flags {
	f := flags{flag.NewFlagSet("ahoy "+name, flag.ContinueOnError)}
	f.Usage = func() {
		fmt.Fprintf(f.Output(), "%s\n\n", about)
		f.PrintDefaults()
	}
	return f
}

// parse reads the environment first, so the command line wins.
func (f flags) parse(args []string) error {
	var bad error
	f.VisitAll(func(g *flag.Flag) {
		key := "AHOY_" + strings.ToUpper(strings.ReplaceAll(g.Name, "-", "_"))
		if v, ok := os.LookupEnv(key); ok && v != "" {
			if err := f.Set(g.Name, v); err != nil {
				bad = fmt.Errorf("%s: %w", key, err)
			}
		}
	})
	if bad != nil {
		return bad
	}
	return f.Parse(args)
}

func (f flags) data() *string {
	return f.String("data", dataDir(), "the `folder` that holds everything Ahoy remembers")
}

// installed is where the server of the package for Debian keeps its things.
const installed = "/var/lib/ahoy"

func dataDir() string {
	if d := os.Getenv("STATE_DIRECTORY"); d != "" { // set by systemd
		return d
	}
	if _, err := os.Stat(filepath.Join(installed, "ahoy.db")); err == nil {
		return installed
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "ahoy")
	}
	return "ahoy-data"
}

func open(dir string, create bool) (*store.DB, error) {
	path := filepath.Join(dir, "ahoy.db")
	if create {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	} else if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("there is no Ahoy in %s that you may read. Try sudo, or say where it is with --data", dir)
	}
	return store.Open(path)
}

// giveBack leaves nothing behind that belongs to root when a captain used sudo, or
// the server, which runs as another user, could no longer write there.
func giveBack(dir string) {
	if os.Geteuid() != 0 {
		return
	}
	all, _ := filepath.Glob(filepath.Join(dir, "ahoy.db*"))
	for _, f := range all {
		_ = giveTo(f, dir)
	}
}

func link(args []string) error {
	f := newFlags("link", "Makes a link that signs a captain in on a new phone. It works once, for an hour.\nUsage: ahoy link [settings] [name]")
	dir := f.data()
	if err := f.parse(args); err != nil {
		return err
	}
	db, err := open(*dir, false)
	if err != nil {
		return newer(err, append([]string{"link"}, args...)...)
	}
	defer giveBack(*dir)
	defer db.Close()
	at := "http://localhost:8080"
	if err := db.Do(func(tx *store.Tx) error {
		v, ok, err := tx.Setting("url")
		if ok {
			at = string(v)
		}
		return err
	}); err != nil {
		return err
	}
	// Nobody has set up a home here yet: the first link again.
	if token, err := server.SetupToken(db); err != nil || token != "" {
		if err == nil {
			fmt.Printf("Open this link to set up your home:\n\n  %s/#setup=%s\n\n", at, token)
		}
		return err
	}
	token, who, err := server.CaptainLink(db, strings.Join(f.Args(), " "))
	if err != nil {
		return err
	}
	fmt.Printf("Open this link on %s's phone within an hour. It works once:\n\n  %s/#join=%s\n\n", who.Name, at, token)
	return nil
}

func backup(ctx context.Context, args []string) error {
	f := newFlags("backup", "Saves a copy of everything Ahoy remembers. The server can keep running.\nUsage: ahoy backup [settings] file")
	dir := f.data()
	if err := f.parse(args); err != nil {
		return err
	}
	if f.NArg() != 1 {
		return errors.New("say where the copy goes, such as: ahoy backup ahoy-copy.db")
	}
	if _, err := os.Stat(f.Arg(0)); err == nil {
		return fmt.Errorf("%s is already there", f.Arg(0))
	}
	db, err := open(*dir, false)
	if err != nil {
		return newer(err, append([]string{"backup"}, args...)...)
	}
	defer giveBack(*dir)
	defer db.Close()
	if err := db.Backup(ctx, f.Arg(0)); err != nil {
		return err
	}
	fmt.Println("Saved to", f.Arg(0)+". It holds names, call times, messages and phone keys, so keep it private.")
	return nil
}
