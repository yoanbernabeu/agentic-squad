// Package upgrade holds the proofs that servers running a released kit update to this one: the
// real released kits and binaries, downloaded from GitHub (checksums checked), installed in
// temporary folders with a squad rendered and applied, then updated with their own update.sh and
// synced with this kit. Nothing of the machine running them is read or written: HOME, the kit,
// the squad's home, the bots and the forge (a fake gh) are all temporary.
//
// They need the network, python3 with PyYAML (what the released kits run), bash, git, tar and
// sha256sum, so they run on their own, never skipped:
//
//	go test -tags upgrade ./internal/upgrade
package upgrade
