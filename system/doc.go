// Package system has what a test needs to see a tunnel on a real computer, with
// real programs (F2, K). Such a test changes the network of the computer it
// runs on, so it only does when DXTUN_SYSTEM is set, as an administrator:
// .github/workflows/system.yml runs them on machines that are thrown away.
//
// On Linux a home and the world behind it are made for the tests, and the
// computer itself is left alone.
package system
