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
package mibdiag

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
)

type fakeRT struct {
	body    string
	err     error
	nilBody bool
}

func (f fakeRT) RoundTrip(*http.Request) (*http.Response, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.nilBody {
		return &http.Response{StatusCode: 200}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(f.body))}, nil
}

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("read failed") }
func (failingBody) Close() error             { return nil }

type failingReadRT struct{}

func (failingReadRT) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Body: failingBody{}}, nil
}

func run(t *testing.T, next http.RoundTripper, method, path string) (*http.Response, error, *logrustest.Hook) {
	t.Helper()
	logger, hook := logrustest.NewNullLogger()
	rt := &ConversationLogger{Next: next, Log: logrus.NewEntry(logger)}
	res, err := rt.RoundTrip(&http.Request{Method: method, URL: &url.URL{Path: path}})
	return res, err, hook
}

func TestLogsCreatedDraftConversationAndKeepsBody(t *testing.T) {
	body := `{"Code":1000,"Message":{"ID":"m1","ConversationID":"c1","Subject":"secret subject","Sender":{"Address":"a@b.c"}}}`
	res, err, hook := run(t, fakeRT{body: body}, http.MethodPost, "/mail/v4/messages")
	require.NoError(t, err)
	got, _ := io.ReadAll(res.Body)
	require.Equal(t, body, string(got))
	require.Len(t, hook.AllEntries(), 1)
	e := hook.LastEntry()
	require.Equal(t, "mib: created message conversation", e.Message)
	require.Equal(t, logrus.Fields{"message": Fingerprint("m1"), "conversation": Fingerprint("c1")}, e.Data)
}

func TestLogsSmallLookupOnlyWithIDs(t *testing.T) {
	body := `{"Messages":[{"ID":"p1","ConversationID":"c9","Subject":"x","ToList":[{"Address":"a@b.c"}]}]}`
	_, err, hook := run(t, fakeRT{body: body}, http.MethodPost, "/api/mail/v4/messages")
	require.NoError(t, err)
	require.Len(t, hook.AllEntries(), 1)
	require.Equal(t, logrus.Fields{"message": Fingerprint("p1"), "conversation": Fingerprint("c9")}, hook.LastEntry().Data)
}

func TestSkipsLargePagesOtherRequestsAndBadBodies(t *testing.T) {
	big := `{"Messages":[` + strings.Repeat(`{"ID":"x","ConversationID":"y"},`, maxListed) + `{"ID":"x","ConversationID":"y"}]}`
	cases := []struct {
		name   string
		next   http.RoundTripper
		method string
		path   string
	}{
		{"sync page", fakeRT{body: big}, http.MethodPost, "/mail/v4/messages"},
		{"GET", fakeRT{body: `{"Message":{"ID":"m"}}`}, http.MethodGet, "/mail/v4/messages"},
		{"other path", fakeRT{body: `{"Message":{"ID":"m"}}`}, http.MethodPost, "/core/v4/events"},
		{"not json", fakeRT{body: `<html>`}, http.MethodPost, "/mail/v4/messages"},
		{"no ID", fakeRT{body: `{"Message":{}}`}, http.MethodPost, "/mail/v4/messages"},
		{"nil body", fakeRT{nilBody: true}, http.MethodPost, "/mail/v4/messages"},
		{"read error", failingReadRT{}, http.MethodPost, "/mail/v4/messages"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err, hook := run(t, c.next, c.method, c.path)
			require.NoError(t, err)
			require.NotNil(t, res)
			require.Empty(t, hook.AllEntries())
		})
	}
}

func TestPassesTransportErrorThrough(t *testing.T) {
	boom := errors.New("network down")
	res, err, hook := run(t, fakeRT{err: boom}, http.MethodPost, "/mail/v4/messages")
	require.ErrorIs(t, err, boom)
	require.Nil(t, res)
	require.Empty(t, hook.AllEntries())
}

func TestNilNextUsesDefaultTransport(t *testing.T) {
	logger, _ := logrustest.NewNullLogger()
	rt := &ConversationLogger{Log: logrus.NewEntry(logger)}
	// An unsupported scheme fails inside http.DefaultTransport without any network access.
	_, err := rt.RoundTrip(&http.Request{Method: http.MethodGet, URL: &url.URL{Scheme: "mib-none", Path: "/"}, Header: http.Header{}})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported protocol scheme")
}

func TestFingerprint(t *testing.T) {
	require.Equal(t, "", Fingerprint(""))
	require.Len(t, Fingerprint("abc"), 12)
	require.Equal(t, "ba7816bf8f01", Fingerprint("abc"))
	require.NotEqual(t, Fingerprint("abc"), Fingerprint("abd"))
}
