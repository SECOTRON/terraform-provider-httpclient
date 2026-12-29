// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import "time"

// Retry limits how often and how fast a request is repeated.
type Retry struct {
	MaxAttempts      int
	MinWait, MaxWait time.Duration
}
