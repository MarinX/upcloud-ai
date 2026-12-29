package upc

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"
)

// fakeKeyring records what it was asked for and returns a fixed answer.
type fakeKeyring struct {
	val   string
	err   error
	calls int

	gotService, gotUser string
}

func (f *fakeKeyring) Get(service, user string) (string, error) {
	f.calls++
	f.gotService, f.gotUser = service, user
	return f.val, f.err
}

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestResolveToken(t *testing.T) {
	errDBus := errors.New("dbus: no secret service")

	tests := []struct {
		name        string
		env         map[string]string
		kr          *fakeKeyring // nil means no keyring
		wantToken   string
		wantSource  TokenSource
		wantErr     error  // checked with errors.Is
		wantErrText string // must appear in the error message
		wantKRCalls int
	}{
		{
			name:       "env wins, keyring not asked",
			env:        map[string]string{"UPCLOUD_TOKEN": "ucat_env"},
			kr:         &fakeKeyring{val: "ucat_kr"},
			wantToken:  "ucat_env",
			wantSource: SourceEnv,
		},
		{
			name:       "env is trimmed",
			env:        map[string]string{"UPCLOUD_TOKEN": "  ucat_env\n"},
			wantToken:  "ucat_env",
			wantSource: SourceEnv,
		},
		{
			name:        "whitespace-only env falls through to keyring",
			env:         map[string]string{"UPCLOUD_TOKEN": " \t\n"},
			kr:          &fakeKeyring{val: "ucat_kr"},
			wantToken:   "ucat_kr",
			wantSource:  SourceKeyring,
			wantKRCalls: 1,
		},
		{
			name:        "keyring value is trimmed",
			kr:          &fakeKeyring{val: " ucat_kr\n"},
			wantToken:   "ucat_kr",
			wantSource:  SourceKeyring,
			wantKRCalls: 1,
		},
		{
			name:        "keyring not found",
			kr:          &fakeKeyring{err: keyring.ErrNotFound},
			wantErr:     ErrNoToken,
			wantErrText: "upctl account login --with-token",
			wantKRCalls: 1,
		},
		{
			name:        "keyring wrapped not found",
			kr:          &fakeKeyring{err: fmt.Errorf("lookup: %w", keyring.ErrNotFound)},
			wantErr:     ErrNoToken,
			wantKRCalls: 1,
		},
		{
			name:        "keyring empty value",
			kr:          &fakeKeyring{val: "  "},
			wantErr:     ErrNoToken,
			wantKRCalls: 1,
		},
		{
			name:        "keyring broken is reported",
			kr:          &fakeKeyring{err: errDBus},
			wantErr:     errDBus,
			wantErrText: "dbus: no secret service",
			wantKRCalls: 1,
		},
		{
			name:    "nil keyring, no env",
			wantErr: ErrNoToken,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var kr Keyring
			if tc.kr != nil {
				kr = tc.kr
			}

			token, src, err := ResolveToken(env(tc.env), kr)

			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want errors.Is %v", err, tc.wantErr)
				}
				if !errors.Is(err, ErrNoToken) {
					t.Errorf("err = %v, want it to wrap ErrNoToken too", err)
				}
				if !strings.Contains(err.Error(), tc.wantErrText) {
					t.Errorf("err = %q, want it to contain %q", err, tc.wantErrText)
				}
				if token != "" || src != "" {
					t.Errorf("got token %q source %q with an error, want both empty", token, src)
				}
			} else {
				if err != nil {
					t.Fatalf("unexpected err: %v", err)
				}
				if token != tc.wantToken || src != tc.wantSource {
					t.Errorf("got (%q, %q), want (%q, %q)", token, src, tc.wantToken, tc.wantSource)
				}
			}

			if tc.kr != nil {
				if tc.kr.calls != tc.wantKRCalls {
					t.Errorf("keyring calls = %d, want %d", tc.kr.calls, tc.wantKRCalls)
				}
				if tc.kr.calls > 0 && (tc.kr.gotService != "UpCloud" || tc.kr.gotUser != "") {
					t.Errorf("keyring asked for (%q, %q), want (\"UpCloud\", \"\")", tc.kr.gotService, tc.kr.gotUser)
				}
			}
		})
	}
}

func TestResolveTokenIgnoresBasicAuthEnv(t *testing.T) {
	e := env(map[string]string{"UPCLOUD_USERNAME": "user", "UPCLOUD_PASSWORD": "pass"})
	_, _, err := ResolveToken(e, &fakeKeyring{err: keyring.ErrNotFound})
	if !errors.Is(err, ErrNoToken) {
		t.Fatalf("err = %v, want ErrNoToken", err)
	}
}

func TestResolveTokenNeverLeaksToken(t *testing.T) {
	const secret = "ucat_MUST_NOT_LEAK"
	// A keyring that returns a value together with an error: the value must be
	// ignored and must not show up in the error.
	_, _, err := ResolveToken(env(nil), &fakeKeyring{val: secret, err: errors.New("partial read")})
	if err == nil {
		t.Fatal("want error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Fatalf("error leaks the token: %q", err)
	}
}

func TestSourceValues(t *testing.T) {
	// These strings are logged by callers, so they are part of the contract.
	if SourceEnv != "env:UPCLOUD_TOKEN" || SourceKeyring != "keyring:UpCloud" {
		t.Fatalf("got %q, %q", SourceEnv, SourceKeyring)
	}
}
