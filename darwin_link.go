//go:build darwin && cgo

package main

// Wails v2.8.2's macOS file-dialog code references UTType from the
// UniformTypeIdentifiers framework but does not add that framework to its cgo
// LDFLAGS. Recent Command Line Tools SDKs therefore fail to link a local macOS
// build with an undefined _OBJC_CLASS_$_UTType symbol. Adding the framework
// here keeps local development on macOS working; Windows builds (CGO disabled)
// do not compile this file.

/*
#cgo LDFLAGS: -framework UniformTypeIdentifiers
*/
import "C"
