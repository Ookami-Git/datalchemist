package proxyconf

import (
	"errors"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		want    string
		wantErr string
	}{
		{name: "vide", raw: "", want: ""},
		{name: "espaces seuls", raw: "   ", want: ""},
		{name: "http", raw: "http://proxy.lan:3128", want: "http://proxy.lan:3128"},
		{name: "https", raw: " https://proxy.lan ", want: "https://proxy.lan"},
		{name: "socks5", raw: "socks5://proxy.lan:1080", want: "socks5://proxy.lan:1080"},
		{name: "identifiants dans l'adresse", raw: "http://user:pass@proxy.lan:3128", wantErr: "champs"},
		{name: "schéma inconnu", raw: "ftp://proxy.lan", wantErr: "schéma"},
		{name: "sans schéma", raw: "proxy.lan:3128", wantErr: "schéma"},
		{name: "sans hôte", raw: "http://", wantErr: "hôte"},
		{name: "illisible", raw: "http://[::1", wantErr: "invalide"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.raw)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !errors.Is(err, ErrInvalid) {
					t.Fatalf("err = %v, attendu %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if got != nil {
					t.Fatalf("got = %v, attendu nil", got)
				}
				return
			}
			if got.String() != tc.want {
				t.Fatalf("got = %q, attendu %q", got.String(), tc.want)
			}
		})
	}
}

func TestURLAddsOptionalCredentials(t *testing.T) {
	cases := []struct {
		name, user, pass, want string
	}{
		{name: "sans identifiants", want: "http://proxy.lan:3128"},
		{name: "identifiant seul", user: "alice", want: "http://alice@proxy.lan:3128"},
		{name: "identifiant et mot de passe", user: "alice", pass: "s3cret", want: "http://alice:s3cret@proxy.lan:3128"},
		{name: "mot de passe sans identifiant ignoré", pass: "s3cret", want: "http://proxy.lan:3128"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := URL("http://proxy.lan:3128", tc.user, tc.pass)
			if err != nil {
				t.Fatal(err)
			}
			if got.String() != tc.want {
				t.Fatalf("got = %q, attendu %q", got.String(), tc.want)
			}
		})
	}
}

func TestURLEmptyAddressIsNil(t *testing.T) {
	got, err := URL("", "alice", "s3cret")
	if err != nil || got != nil {
		t.Fatalf("got = %v, err = %v", got, err)
	}
}
