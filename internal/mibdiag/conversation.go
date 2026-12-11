// Copyright (c) 2026 Proton AG
//
// This file is part of Proton Mail Bridge.
//
// Proton Mail Bridge is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// Proton Mail Bridge is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with Proton Mail Bridge.  If not, see <https://www.gnu.org/licenses/>.
// Package mibdiag holds temporary diagnostics of the mib fork.
package mibdiag

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"

	"github.com/sirupsen/logrus"
)

// maxListed limits logging of message lists to small lookups, not mailbox sync pages.
const maxListed = 5

type idPair struct {
	ID             string
	ConversationID string
}

// Fingerprint returns a short SHA-256 prefix of id, enough to compare IDs in the log
// without writing the IDs themselves. Empty stays empty.
func Fingerprint(id string) string {
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:6])
}

// ConversationLogger wraps an API round tripper and logs, for POST /mail/v4/messages
// (draft creation and metadata lookups), only fingerprints of the message and
// conversation IDs from the response. IDs, bodies, subjects and addresses are never logged.
type ConversationLogger struct {
	Next http.RoundTripper
	Log  *logrus.Entry
}

func (t *ConversationLogger) RoundTrip(req *http.Request) (*http.Response, error) {
	next := t.Next
	if next == nil {
		next = http.DefaultTransport
	}

	res, err := next.RoundTrip(req)
	if err != nil || res == nil || res.Body == nil {
		return res, err
	}
	if req.Method != http.MethodPost || req.URL.Path != "/mail/v4/messages" && req.URL.Path != "/api/mail/v4/messages" {
		return res, err
	}

	body, readErr := io.ReadAll(res.Body)
	_ = res.Body.Close()
	res.Body = io.NopCloser(bytes.NewReader(body))
	if readErr != nil {
		return res, err
	}

	var parsed struct {
		Message  *idPair
		Messages []idPair
	}
	if json.Unmarshal(body, &parsed) != nil {
		return res, err
	}

	if parsed.Message != nil && parsed.Message.ID != "" {
		t.Log.WithFields(logrus.Fields{
			"message":      Fingerprint(parsed.Message.ID),
			"conversation": Fingerprint(parsed.Message.ConversationID),
		}).Info("mib: created message conversation")
	}
	if n := len(parsed.Messages); n > 0 && n <= maxListed {
		for _, m := range parsed.Messages {
			t.Log.WithFields(logrus.Fields{
				"message":      Fingerprint(m.ID),
				"conversation": Fingerprint(m.ConversationID),
			}).Info("mib: looked up message conversation")
		}
	}
	return res, err
}
