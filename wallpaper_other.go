//go:build !windows

package main

import "errors"

const canSnapshotDesktop = false

func desktopSnapshot() ([]byte, error) { return nil, errors.New("solo en Windows") }
