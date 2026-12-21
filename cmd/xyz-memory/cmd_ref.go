package main

import "os"

// executablePathFn tells which program is running; tests replace it.
var executablePathFn = os.Executable

// cmdRef is how a hint names this program (stub: the real one comes in the next commit).
func cmdRef() string { return "xyz-memory" }

// studioUnauthorizedText is the 401 page text (stub: still the old wording).
func studioUnauthorizedText() string { return studioUnauthorized }
