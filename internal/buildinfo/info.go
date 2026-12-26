package buildinfo

// These variables are populated by the release build through Go linker flags.
// Defaults keep local development builds identifiable.
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildTime = "unknown"
)

// String returns a concise, stable representation for command-line output.
func String() string {
	return "HEX " + Version + " (commit " + Commit + ", built " + BuildTime + ")"
}
