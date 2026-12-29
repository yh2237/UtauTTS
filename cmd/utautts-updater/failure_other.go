//go:build !windows

package main

import "os"

func notifyUpdateFailure(err error) {
	message := "unknown error"
	if err != nil {
		message = err.Error()
	}
	_ = os.Setenv("UTAUTTS_UPDATE_ERROR", message)
}
