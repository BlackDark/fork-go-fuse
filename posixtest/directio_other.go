// Copyright 2019 the Go-FUSE Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build !linux

package posixtest

import "testing"

// DirectIO is Linux-only (syscall.O_DIRECT).
func DirectIO(t *testing.T, mnt string) {
	t.Skip("O_DIRECT not available on this platform")
}
