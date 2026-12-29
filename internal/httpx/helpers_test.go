// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"io"
	"log"
)

func discardLog() *log.Logger { return log.New(io.Discard, "", 0) }
