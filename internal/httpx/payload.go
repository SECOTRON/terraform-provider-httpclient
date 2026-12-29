// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Payload is a request body. At most one field may be set; the zero value sends none.
type Payload struct {
	JSON      any
	Text      *string
	Form      map[string]string
	File      string // path of a file to send as is
	Multipart []Part
}

// Part is one part of a multipart form: a value or a file.
type Part struct {
	Name, Value, FilePath, FileName, ContentType string
}

const binary = "application/octet-stream"

// encode builds the body. It runs again for every attempt, so files are read afresh.
func (p Payload) encode() (body []byte, contentType string, err error) {
	count := 0
	for _, set := range []bool{p.JSON != nil, p.Text != nil, p.Form != nil, p.File != "", p.Multipart != nil} {
		if set {
			count++
		}
	}
	if count > 1 {
		return nil, "", errors.New("a request can have only one kind of body")
	}
	switch {
	case p.JSON != nil:
		body, err = json.Marshal(p.JSON)
		return body, "application/json", err
	case p.Text != nil:
		return []byte(*p.Text), "text/plain; charset=utf-8", nil
	case p.Form != nil:
		values := url.Values{}
		for k, v := range p.Form {
			values.Set(k, v)
		}
		return []byte(values.Encode()), "application/x-www-form-urlencoded", nil
	case p.File != "":
		body, err = os.ReadFile(p.File)
		return body, binary, err
	case p.Multipart != nil:
		return encodeMultipart(p.Multipart)
	}
	return nil, "", nil
}

func encodeMultipart(parts []Part) ([]byte, string, error) {
	var out bytes.Buffer
	w := multipart.NewWriter(&out)
	for _, p := range parts {
		content, name := []byte(p.Value), p.FileName
		if p.FilePath != "" {
			if p.Value != "" {
				return nil, "", fmt.Errorf("multipart part %q has both a value and a file", p.Name)
			}
			var err error
			if content, err = os.ReadFile(p.FilePath); err != nil {
				return nil, "", err
			}
			if name == "" {
				name = filepath.Base(p.FilePath)
			}
			if p.ContentType == "" {
				p.ContentType = binary
			}
		}
		params := map[string]string{"name": p.Name}
		if name != "" {
			params["filename"] = name
		}
		header := textproto.MIMEHeader{"Content-Disposition": {mime.FormatMediaType("form-data", params)}}
		if p.ContentType != "" {
			header.Set("Content-Type", p.ContentType)
		}
		part, err := w.CreatePart(header)
		if err != nil {
			return nil, "", err
		}
		if _, err := part.Write(content); err != nil {
			return nil, "", err
		}
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return out.Bytes(), w.FormDataContentType(), nil
}

// decodeAs exposes a response that is not JSON as {content: string}.
func decodeAs(format string, raw []byte) any {
	if format == "base64" {
		return map[string]any{"content": base64.StdEncoding.EncodeToString(raw)}
	}
	return map[string]any{"content": strings.ToValidUTF8(string(raw), "\ufffd")}
}
