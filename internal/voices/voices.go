// Package voices holds what Ahoy says and plays into telephones, which have no
// screen: sentences, made by tools/voice/speak.py, and the fun sounds, made by
// tools/voice/fun.mjs. All of it is raw G.711 mu-law, 8000 samples a second.
package voices

import "embed"

//go:embed *.ul
var files embed.FS

// Line gives one recorded sentence, or nothing when there is none of that name.
func Line(name string) []byte { b, _ := files.ReadFile(name + ".ul"); return b }

// Fun gives one of the sounds a child can play into a call.
func Fun(name string) []byte { return Line("fun-" + name) }
