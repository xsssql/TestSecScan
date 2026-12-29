//go:build windows

package main

import "os"

func selfPID() int { return os.Getpid() }
