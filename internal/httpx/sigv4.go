// Copyright (c) SECOTRON
// SPDX-License-Identifier: MPL-2.0

package httpx

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
)

// SigV4 signs requests for AWS. Without an access key it uses the standard AWS
// credential chain.
type SigV4 struct {
	Region, Service, AccessKeyID, SecretAccessKey, SessionToken string
}

func (c *Client) newSigV4(s SigV4) (authenticator, error) {
	if s.Region == "" || s.Service == "" {
		return nil, errors.New("AWS signing needs a region and a service")
	}
	if (s.AccessKeyID == "") != (s.SecretAccessKey == "") {
		return nil, errors.New("AWS signing needs both an access key ID and a secret access key, or neither")
	}
	var source aws.CredentialsProvider
	if s.AccessKeyID != "" {
		source = credentials.NewStaticCredentialsProvider(s.AccessKeyID, s.SecretAccessKey, s.SessionToken)
	} else {
		loaded, err := config.LoadDefaultConfig(context.Background(), config.WithRegion(s.Region))
		if err != nil {
			return nil, fmt.Errorf("loading the AWS configuration: %w", err)
		}
		source = loaded.Credentials
	}
	signer := v4.NewSigner(func(o *v4.SignerOptions) { o.DisableURIPathEscaping = s.Service == "s3" })
	return authFunc(func(req *http.Request, body []byte) error {
		creds, err := source.Retrieve(req.Context())
		if err != nil {
			return fmt.Errorf("getting AWS credentials: %w", err)
		}
		c.remember("aws", creds.SecretAccessKey, creds.SessionToken)
		sum := sha256.Sum256(body)
		hash := hex.EncodeToString(sum[:])
		if s.Service == "s3" {
			req.Header.Set("X-Amz-Content-Sha256", hash)
		}
		return signer.SignHTTP(req.Context(), creds, req, hash, s.Service, s.Region, c.now())
	}), nil
}
