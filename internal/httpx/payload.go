// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import "encoding/json"

// Payload is a request body. The zero value sends none.
type Payload struct {
	JSON any
}

func (p Payload) encode() (body []byte, contentType string, err error) {
	if p.JSON == nil {
		return nil, "", nil
	}
	body, err = json.Marshal(p.JSON)
	return body, "application/json", err
}
